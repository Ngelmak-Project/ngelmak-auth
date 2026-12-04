package db

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"sync"
	"time"

	"auth.ngelmak.org/config"
	"auth.ngelmak.org/internal/infra/secrets"
	"auth.ngelmak.org/pkg/logger"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

var (
	ErrMigrationFailed = errors.New("db: migration failed")
)

type Database struct {
	sql  *sql.DB
	gorm *gorm.DB

	ready     chan struct{} // closed when ping succeeds
	migration chan error    // closed when migration finishes (nil on success)

	done chan struct{}
	err  error
	once sync.Once
}

// New creates the database instance and validates the connection with Ping.
// Migrations run in the background; call Wait() to block until they finish.
func New(ctx context.Context, cfg *config.AppConfig, store *secrets.Store) (*Database, error) {
	base, err := pgx.ParseConfig(fmt.Sprintf(
		"host=%s port=%d dbname=%s sslmode=%s TimeZone=%s search_path=%s",
		cfg.DB.Host, cfg.DB.Port, cfg.DB.Name, cfg.DB.SSLMode, cfg.DB.Timezone, cfg.DB.Schema,
	))
	if err != nil {
		return nil, fmt.Errorf("db config: %w", err)
	}

	sqlDB := sql.OpenDB(&connector{store: store, role: cfg.DB.DBRole, base: *base})
	sqlDB.SetMaxOpenConns(cfg.DB.MaxOpenConns)
	sqlDB.SetMaxIdleConns(cfg.DB.MaxIdleConns)
	sqlDB.SetConnMaxLifetime(cfg.DB.ConnMaxLifetime)
	sqlDB.SetConnMaxIdleTime(cfg.DB.ConnMaxIdle)

	g, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{
		DisableAutomaticPing: true,
	})
	if err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("gorm open: %w", err)
	}

	d := &Database{
		sql:  sqlDB,
		gorm: g,

		ready:     make(chan struct{}),
		done:      make(chan struct{}),
		migration: make(chan error),
	}

	logger.Log.Debug("db: validating connection")
	if err := d.Ping(ctx); err != nil {
		return nil, err
	}
	close(d.ready)
	logger.Log.Info("db: connection validated")

	go d.runMigrations(ctx, cfg.Env == config.DEV)

	return d, nil
}

// Ping checks the connection, bounded by a 5-second timeout.
func (d *Database) Ping(ctx context.Context) error {
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	if err := d.sql.PingContext(pingCtx); err != nil {
		d.Stop(err)
		return fmt.Errorf("db ping: %w", err)
	}

	logger.Log.Debug("db: ping ok")
	return nil
}

// Stop ends the renew loop.
// stop records the reason and signals shutdown. Only the first call takes effect.
func (d *Database) Stop(err error) {
	d.once.Do(func() {
		d.sql.Close()
		d.err = err   // written before close...
		close(d.done) // ...so readers that see the close also see err
	})
}

// Done returns a channel that is closed when the service stops.
func (d *Database) Done() <-chan struct{} {
	return d.done
}

// Err returns nil while the service is running, and the stop reason after Done is closed.
func (d *Database) Err() error {
	select {
	case <-d.done:
		return d.err
	default:
		return nil
	}
}

func (d *Database) GORM() *gorm.DB {
	return d.gorm
}

// connector builds a driver connection with the latest credentials for role.
// A new inner connector is created only when the credentials change.
type connector struct {
	store *secrets.Store
	role  string
	base  pgx.ConnConfig

	mu    sync.Mutex
	user  string
	pass  string
	inner driver.Connector
}

// Connect is called by database/sql when the pool needs a new connection.
func (c *connector) Connect(ctx context.Context) (driver.Conn, error) {
	inner, err := c.current(ctx)
	if err != nil {
		return nil, err
	}
	return inner.Connect(ctx)
}

func (c *connector) Driver() driver.Driver {
	return stdlib.GetDefaultDriver()
}

// current returns the inner connector for the latest credentials.
// The Vault lookup happens before taking the lock.
func (c *connector) current(ctx context.Context) (driver.Connector, error) {
	user, pass, err := c.store.DB(ctx, c.role)
	if err != nil {
		return nil, fmt.Errorf("db credentials: %w", err)
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if c.inner != nil && user == c.user && pass == c.pass {
		return c.inner, nil
	}

	cfg := c.base.Copy()
	cfg.User = user
	cfg.Password = pass
	c.inner = stdlib.GetConnector(*cfg)
	c.user, c.pass = user, pass
	return c.inner, nil
}

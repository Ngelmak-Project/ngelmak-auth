package config

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

// Environment represents the application environment
type Environment string

const (
	DEV  Environment = "development"
	PROD Environment = "production"
)

// String implements fmt.Stringer for Environment.
func (e Environment) String() string {
	switch e {
	case PROD:
		return "🔴 [PROD] production"
	case DEV:
		return "🟢 [DEV] development"
	default:
		return "⚪ [?] unknown"
	}
}

func (e Environment) Short() string {
	switch e {
	case PROD:
		return "prod"
	case DEV:
		return "dev"
	default:
		return "unknown"
	}
}

type AppConfig struct {
	Name             string
	Env              Environment
	Version          string
	Listen           string
	TLSCertFile      string
	TLSKeyFile       string
	TrustedProxies   []string // e.g. []string{"10.20.0.0/24"}
	AllowOrigins     []string // e.g. []string{"https://app.example.com", "https://admin.example.com"}
	AllowCredentials bool
	BootstrapTimeout time.Duration

	Redis RedisConfig
	Vault VaultConfig
	DB    DatabaseConfig
	JWT   JWTConfig
	Email EmailConfig
}

type VaultConfig struct {
	Address string

	KVMount      string // default "secret"
	DBMount      string // default "database"
	TransitMount string // default "transit"

	RoleID   string
	SecretID string
	FilerURL string
}

func (c *VaultConfig) KvPath(p string) string         { return c.KVMount + "/data/" + p }
func (c *VaultConfig) DbPath(r string) string         { return c.DBMount + "/static-creds/" + r }
func (c *VaultConfig) TransitEncrypt(k string) string { return c.TransitMount + "/encrypt/" + k }
func (c *VaultConfig) TransitDecrypt(k string) string { return c.TransitMount + "/decrypt/" + k }

type DatabaseConfig struct {
	Host            string        // PostgreSQL host address
	Port            int           // PostgreSQL listening port
	Name            string        // Database name to connect to
	SSLMode         string        // One of: disable, allow, prefer, require, verify-ca, verify-full
	Timezone        string        // Session timezone (e.g. "UTC")
	Schema          string        // Default search_path schema
	MaxOpenConns    int           // Maximum number of open connections in the pool
	MaxIdleConns    int           // Maximum number of idle connections in the pool
	ConnMaxLifetime time.Duration // Maximum amount of time a connection may be reused
	ConnMaxIdle     time.Duration // Maximum amount of time a connection may be idle
	AutoMigrate     bool          // Whether to run GORM AutoMigrate on startup
	DBRole          string        // Vault database role for static credential lookup
}

type JWTConfig struct {
	Issuer     string
	Audience   string
	AccessTTL  time.Duration
	RefreshTTL time.Duration
	JWTPath    string // vault kv secret path
}

type EmailConfig struct {
	SMTPHost       string
	SMTPPort       int
	SMTPUsername   string
	SMTPPassword   string
	SMTPRequireTLS bool

	FromName      string
	FromEmail     string
	DefaultLocale string
	Workers       int
	BufferSize    int
	SendTimeout   time.Duration
	SMTPPath      string // vault kv secret path
}

type RedisConfig struct {
	Host         string
	Port         string
	Password     string
	DB           int
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
	PoolSize     int
}

// HasTLS reports whether both cert files are present.
func (c *AppConfig) HasTLS() bool {
	return c.TLSCertFile != "" && c.TLSKeyFile != ""
}

func Load() (*AppConfig, error) {
	if err := loadDotenv(".env"); err != nil {
		return nil, fmt.Errorf("config: dotenv: %w", err)
	}

	l := &loader{}

	env := DEV
	// Resolve allowed origins based on environment.
	var allowOrigins []string

	switch strings.ToLower(l.str("ENV", "development")) {
	case "dev", "development":
		env = DEV
		allowOrigins = []string{"*"} // dev: allow all (no credentials)

	case "prod", "production":
		env = PROD
		// prod: only the gateway container's origin
		allowOrigins = []string{"http://gateway:3727"} // adjust host/port to match your docker-compose service name + port

	default:
		l.errs = append(l.errs, errors.New("config: ENV must be development or production"))
	}

	cfg := &AppConfig{
		Name:    "Ngelmak Auth",
		Version: "1.0.0",
		Env:     env,

		Listen:         ":" + l.str("PORT", "37237"),
		TLSCertFile:    l.str("TLS_CERT_FILE", ""),
		TLSKeyFile:     l.str("TLS_KEY_FILE", ""),
		TrustedProxies: l.envList("TRUSTED_PROXIES", []string{}),

		AllowOrigins:     allowOrigins,
		AllowCredentials: env != DEV, // true in prod, false in dev (since dev uses *)
		BootstrapTimeout: l.duration("BOOTSTRAP_TIMEOUT", 10*time.Second),
		Vault: VaultConfig{
			Address:      l.require("VAULT_ADDR"),
			RoleID:       l.str("VAULT_ROLE_ID", ""),
			SecretID:     l.str("VAULT_SECRET_ID", ""),
			FilerURL:     l.str("VAULT_FILER_URL", ""),
			KVMount:      l.str("VAULT_KV_MOUNT", "secret"),
			DBMount:      l.str("VAULT_DB_MOUNT", "database"),
			TransitMount: l.str("VAULT_TRANS_MOUNT", "transit"),
		},
		DB: DatabaseConfig{
			Host:            l.str("DB_HOST", "localhost"),
			Port:            l.integer("DB_PORT", 5432),
			Name:            l.str("DB_NAME", ""),
			SSLMode:         l.str("DB_SSLMODE", "disable"), // disable, allow, prefer, require, etc.
			Timezone:        l.str("DB_TIMEZONE", "UTC"),
			Schema:          l.str("DB_SCHEMA", "public"),
			MaxOpenConns:    l.integer("DB_MAX_OPEN", 10),
			MaxIdleConns:    l.integer("DB_MAX_IDLE", 5),
			ConnMaxLifetime: l.duration("DB_CONN_MAX_LIFETIME", 5*time.Minute),
			ConnMaxIdle:     l.duration("DB_CONN_MAX_IDLE", 2*time.Minute),
			AutoMigrate:     l.boolean("DB_AUTOMIGRATE", false),
			DBRole:          l.str("VAULT_DB_ROLE", ""),
		},
		JWT: JWTConfig{
			Issuer:     l.str("JWT_ISSUER", "http://localhost"),
			Audience:   l.str("JWT_AUDIENCE", "http://localhost"),
			AccessTTL:  l.duration("JWT_ACCESS_TTL", 12*time.Hour),
			RefreshTTL: l.duration("JWT_REFRESH_TTL", 7*24*time.Hour),
			JWTPath:    l.str("VAULT_JWT_PATH", "jjwt/"+env.Short()), // jjwt/prod|dev
		},
		Email: EmailConfig{
			SMTPHost:       l.str("SMTP_HOST", ""),
			SMTPPort:       l.integer("SMTP_PORT", 587),
			SMTPUsername:   l.str("SMTP_USERNAME", ""),
			SMTPRequireTLS: l.boolean("SMTP_REQUIRE_TLS", true),
			FromName:       l.str("FROM_NAME", ""),
			FromEmail:      l.str("FROM_EMAIL", ""),
			DefaultLocale:  l.str("DEFAULT_LOCALE", "fr"),
			Workers:        l.integer("EMAIL_WORKERS", 4),
			BufferSize:     l.integer("EMAIL_BUFFER_SIZE", 20),
			SendTimeout:    l.duration("EMAIL_SEND_TIMEOUT", 30*time.Second),
			SMTPPath:       l.str("VAULT_SMTP_PATH", "email/noreply/"+env.Short()), // email/noreply/prod|dev
		},
		Redis: RedisConfig{
			Host:         l.str("REDIS_HOST", "localhost"),
			Port:         l.str("REDIS_PORT", "6379"),
			DB:           0,
			ReadTimeout:  l.duration("REDIS_READ_TIMEOUT", 3*time.Second),
			WriteTimeout: l.duration("REDIS_WRITE_TIMEOUT", 3*time.Second),
			PoolSize:     l.integer("REDIS_POOL_SIZE", 10),
		},
	}

	if (cfg.TLSCertFile == "") != (cfg.TLSKeyFile == "") {
		l.errs = append(l.errs, errors.New("config: TLS_CERT_FILE and TLS_KEY_FILE must be set together"))
	}
	if cfg.DB.MaxIdleConns > cfg.DB.MaxOpenConns {
		l.errs = append(l.errs, errors.New("config: DB_MAX_IDLE cannot exceed DB_MAX_OPEN"))
	}
	if cfg.JWT.RefreshTTL <= cfg.JWT.AccessTTL {
		l.errs = append(l.errs, errors.New("config: JWT_REFRESH_TTL must exceed JWT_ACCESS_TTL"))
	}

	if len(l.errs) > 0 {
		return nil, errors.Join(l.errs...)
	}
	return cfg, nil
}

func loadDotenv(path string) error {
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()

	s := bufio.NewScanner(f)
	for s.Scan() {
		line := strings.TrimSpace(s.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		if _, set := os.LookupEnv(k); !set {
			if err := os.Setenv(k, strings.TrimSpace(v)); err != nil {
				return err
			}
		}
	}
	return s.Err()
}

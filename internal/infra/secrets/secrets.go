package secrets

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"auth.ngelmak.org/internal/infra/vault"
	"auth.ngelmak.org/pkg/logger"
)

var ErrEmpty = errors.New("secrets: empty value")

// KVSecret is the latest value of a KV v2 secret.
type KVSecret struct {
	Data    map[string]any
	Version int64
}

// DBCreds is the latest set of credentials for a database role.
type DBCreds struct {
	User, Pass string
}

type kvItem struct {
	secret  KVSecret
	lastGet time.Time
}

type dbItem struct {
	creds   DBCreds
	lastGet time.Time
	next    time.Time // when to re-read for rotation
}

type Store struct {
	vault *vault.Client
	tick  time.Duration // background poll interval
	stale time.Duration // drop cache after this long without a read

	mu      sync.Mutex
	kv      map[string]*kvItem
	db      map[string]*dbItem
	kvSubs  map[string][]chan KVSecret
	dbSubs  map[string][]chan DBCreds
	lastErr error

	cancel context.CancelFunc
	wg     sync.WaitGroup

	done chan struct{}
	err  error
	once sync.Once
}

func New(ctx context.Context, r *vault.Client) (*Store, error) {
	store := &Store{
		vault:  r,
		tick:   30 * time.Second,
		stale:  24 * time.Hour,
		kv:     map[string]*kvItem{},
		db:     map[string]*dbItem{},
		kvSubs: map[string][]chan KVSecret{},
		dbSubs: map[string][]chan DBCreds{},
	}
	if err := r.Start(ctx); err != nil {
		logger.Log.Error("Error while starting the secret engine: %v", err)
		return nil, err
	}

	return store, nil
}

func (s *Store) Start(ctx context.Context) {
	ctx, s.cancel = context.WithCancel(ctx)
	s.wg.Add(1)
	go s.loop(ctx)
}

func (s *Store) Stop() {
	if s.cancel != nil {
		s.cancel()
	}
	s.wg.Wait()

	s.mu.Lock()
	defer s.mu.Unlock()
	for path, chs := range s.kvSubs {
		for _, ch := range chs {
			close(ch)
		}
		delete(s.kvSubs, path)
	}
	for role, chs := range s.dbSubs {
		for _, ch := range chs {
			close(ch)
		}
		delete(s.dbSubs, role)
	}
}

func (s *Store) Err() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lastErr
}

// KV returns one value from a KV v2 secret. The first call reads Vault;
// later calls are served from cache and kept fresh in the background.
func (s *Store) KV(ctx context.Context, path, key string) (string, error) {
	data, err := s.kvData(ctx, path)
	if err != nil {
		return "", err
	}
	v, _ := data[key].(string)
	if v == "" {
		return "", fmt.Errorf("secrets: %s: missing %q", path, key)
	}
	return v, nil
}

// DB returns username and password for a static role. Credentials are
// rotated in the background; if nobody reads for longer than the stale
// window, the next call re-reads Vault.
func (s *Store) DB(ctx context.Context, role string) (string, string, error) {
	s.mu.Lock()
	if it := s.db[role]; it != nil && time.Since(it.lastGet) <= s.stale {
		it.lastGet = time.Now()
		c := it.creds
		s.mu.Unlock()
		return c.User, c.Pass, nil
	}
	s.mu.Unlock()

	if err := s.readDB(ctx, role); err != nil {
		return "", "", err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	it := s.db[role]
	if it == nil {
		return "", "", fmt.Errorf("secrets: role %s: not cached", role)
	}
	it.lastGet = time.Now()
	return it.creds.User, it.creds.Pass, nil
}

// WatchKV sends the current value now and on every change.
func (s *Store) WatchKV(path string) <-chan KVSecret {
	ch := make(chan KVSecret, 1)
	s.mu.Lock()
	defer s.mu.Unlock()
	if it := s.kv[path]; it != nil {
		ch <- it.secret
	}
	s.kvSubs[path] = append(s.kvSubs[path], ch)
	return ch
}

// WatchDB sends the current credentials now and on every rotation.
func (s *Store) WatchDB(role string) <-chan DBCreds {
	ch := make(chan DBCreds, 1)
	s.mu.Lock()
	defer s.mu.Unlock()
	if it := s.db[role]; it != nil {
		ch <- it.creds
	}
	s.dbSubs[role] = append(s.dbSubs[role], ch)
	return ch
}

// ------------------------------------------------------------ internals

// kvData returns the cached data for path, reading Vault if needed.
func (s *Store) kvData(ctx context.Context, path string) (map[string]any, error) {
	s.mu.Lock()
	if it, ok := s.kv[path]; ok && it != nil && time.Since(it.lastGet) <= s.stale {
		it.lastGet = time.Now()
		d := it.secret.Data
		s.mu.Unlock()
		return d, nil
	}
	s.mu.Unlock()

	if err := s.readKV(ctx, path); err != nil {
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	it := s.kv[path]
	if it == nil {
		return nil, fmt.Errorf("secrets: %s: not cached", path)
	}
	it.lastGet = time.Now()
	return it.secret.Data, nil
}

func (s *Store) readKV(ctx context.Context, path string) error {
	sec, err := s.vault.GetKV(ctx, path)
	if err != nil {
		s.setErr(err)
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastErr = nil

	prev := s.kv[path]
	if prev != nil && prev.secret.Version == sec.Version {
		return nil
	}

	it := &kvItem{secret: KVSecret{Data: sec.Data, Version: sec.Version}}
	if prev != nil {
		it.lastGet = prev.lastGet // keep usage time so sweep doesn't drop it
	}
	s.kv[path] = it
	for _, ch := range s.kvSubs[path] {
		sendLatest(ch, it.secret)
	}
	return nil
}

func (s *Store) readDB(ctx context.Context, role string) error {
	c, err := s.vault.GetDBCreds(ctx, role)
	if err != nil {
		s.setErr(err)
		return err
	}
	if c.Username == "" || c.Password == "" {
		err := fmt.Errorf("%w: %s", ErrEmpty, role)
		s.setErr(err)
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastErr = nil

	next := time.Now().Add(s.stale)
	if c.TTL > 0 {
		next = time.Now().Add(c.TTL * 4 / 5)
	}

	prev := s.db[role]
	it := &dbItem{creds: DBCreds{User: c.Username, Pass: c.Password}, next: next}
	if prev != nil {
		it.lastGet = prev.lastGet
	}
	s.db[role] = it

	if prev == nil || prev.creds.Pass != c.Password {
		for _, ch := range s.dbSubs[role] {
			sendLatest(ch, it.creds)
		}
	}
	return nil
}

// sendLatest replaces any unread value in ch with v. It never blocks.
// Callers must hold s.mu, so there is only one sender at a time.
func sendLatest[T any](ch chan T, v T) {
	select {
	case <-ch:
	default:
	}
	select {
	case ch <- v:
	default:
	}
}

func (s *Store) setErr(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastErr = err
}

func (s *Store) loop(ctx context.Context) {
	defer s.wg.Done()
	t := time.NewTicker(s.tick)
	defer t.Stop()
	for {
		select {
		case <-s.vault.Done():
			return
		case <-ctx.Done():
			return
		case <-t.C:
			s.sweep()
		}
	}
}

// sweep refreshes everything still in use and drops entries nobody
// has read within the stale window.
func (s *Store) sweep() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	s.mu.Lock()
	var kvPaths, dbRoles []string
	for p, it := range s.kv {
		if time.Since(it.lastGet) > s.stale {
			delete(s.kv, p)
			continue
		}
		kvPaths = append(kvPaths, p)
	}
	for r, it := range s.db {
		if time.Since(it.lastGet) > s.stale {
			delete(s.db, r)
			continue
		}
		if !time.Now().Before(it.next) {
			dbRoles = append(dbRoles, r)
		}
	}
	s.mu.Unlock()

	for _, p := range kvPaths {
		_ = s.readKV(ctx, p)
	}
	for _, r := range dbRoles {
		_ = s.readDB(ctx, r)
	}
}

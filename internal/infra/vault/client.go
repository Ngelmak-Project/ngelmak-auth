package vault

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sync"
	"time"

	"auth.ngelmak.org/config"
	"auth.ngelmak.org/pkg/logger"
	"github.com/hashicorp/vault-client-go"
	"github.com/hashicorp/vault-client-go/schema"
)

const (
	maxRetries     = 5
	requestTimeout = 5 * time.Second
	renewBuffer    = 5 * time.Second
)

var (
	ErrNotFound = errors.New("vault: not found")
	ErrFatal    = errors.New("vault: fatal — retries exhausted, app must exit")
	ErrStopped  = errors.New("vault: client stopped")
)

// Result is what every read/write returns. Data is map[string]any — the
// raw Vault map. LeaseDuration is in seconds.
type Result struct {
	RequestID     string
	LeaseID       string
	LeaseDuration int
	Renewable     bool
	Data          map[string]any
	Warnings      []string
	Auth          *AuthInfo
}

// AuthInfo is embedded in login results.
type AuthInfo struct {
	ClientToken   string
	LeaseDuration int
	Renewable     bool
}

type Client struct {
	cfg   config.VaultConfig
	hc    *vault.Client
	token string

	mu    sync.RWMutex
	exp   time.Time
	renew bool
	alive chan struct{} // closed on Stop
	stop  context.CancelFunc
	wg    sync.WaitGroup

	done chan struct{}
	err  error
	once sync.Once
}

func New(ctx context.Context, cfg *config.AppConfig) (*Client, error) {
	c := &Client{
		cfg:   cfg.Vault,
		alive: make(chan struct{}),
		done:  make(chan struct{}),
	}

	client, err := vault.New(
		vault.WithAddress(c.cfg.Address),
		vault.WithRequestTimeout(requestTimeout),
	)
	if err != nil {
		logger.Log.Error("vault: client init failed: %s", err.Error())
		return nil, fmt.Errorf("vault client init: %w", err)
	}
	c.hc = client

	if err := c.loginWithRetries(ctx); err != nil {
		return nil, err
	}

	if err := c.Start(ctx); err != nil {
		return nil, err
	}

	return c, nil
}

// Start launches the background renew loop. Call after New.
func (c *Client) Start(ctx context.Context) error {
	ctx, c.stop = context.WithCancel(ctx)
	c.wg.Add(1)
	go c.keepAlive(ctx)
	return nil
}

// Stop ends the renew loop.
// stop records the reason and signals shutdown. Only the first call takes effect.
func (c *Client) Stop(err error) {
	c.once.Do(func() {
		c.err = err // written before close...
		if c.stop != nil {
			c.stop()
		}
		close(c.alive)
		close(c.done) // ...so readers that see the close also see err
	})
	c.wg.Wait()
}

// Done returns a channel that is closed when the service stops.
func (c *Client) Done() <-chan struct{} {
	return c.done
}

// Err returns nil while the service is running, and the stop reason after Done is closed.
func (c *Client) Err() error {
	select {
	case <-c.done:
		return c.err
	default:
		return nil
	}
}

// login re-authenticates via AppRole. Called after New and whenever renewal
// is no longer possible.
func (c *Client) login(ctx context.Context) error {
	logger.Log.Info("🔑 vault: performing AppRole login")

	roleID, secretID, err := resolveCredentials(ctx, &c.cfg)
	if err != nil {
		logger.Log.Error("vault: credential retrieval failed: %s", err.Error())
		return fmt.Errorf("vault credentials: %w", err)
	}

	resp, err := c.hc.Auth.AppRoleLogin(ctx, schema.AppRoleLoginRequest{
		RoleId:   roleID,
		SecretId: secretID,
	})
	if err != nil {
		logger.Log.Error("vault: AppRole login failed: %s", err.Error())
		return fmt.Errorf("vault approle login: %w", err)
	}
	if resp == nil || resp.Auth == nil || resp.Auth.ClientToken == "" {
		logger.Log.Error("vault: login returned no token")
		return errors.New("vault: login returned no token")
	}

	c.setToken(resp.Auth.ClientToken, resp.Auth.LeaseDuration, resp.Auth.Renewable)
	logger.Log.Info("✅ vault: token loaded successfully (renewable=%t ttl=%ds)",
		resp.Auth.Renewable, resp.Auth.LeaseDuration)
	return nil
}

// loginWithRetries retries login up to cfg.MaxRetries times with exponential
// backoff. On exhaustion it logs and calls os.Exit(1).
func (c *Client) loginWithRetries(ctx context.Context) error {
	var lastErr error
	for attempt := 1; attempt <= maxRetries; attempt++ {
		if err := c.login(ctx); err != nil {
			lastErr = err
			logger.Log.Warn("vault: login attempt %d/%d failed: %s", attempt, maxRetries, err.Error())
			if attempt < maxRetries {
				backoff := time.Duration(math.Pow(2, float64(attempt-1))) * time.Second
				if backoff > 30*time.Second {
					backoff = 30 * time.Second
				}
				logger.Log.Info("vault: retrying in %s...", backoff)
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(backoff):
				}
				continue
			}
			break
		}
		return nil
	}

	logger.Log.Error("vault: login failed after %d retries — exiting app. reason: %s", maxRetries, lastErr.Error())

	c.Stop(lastErr)
	return ErrFatal
}

func (c *Client) setToken(tok string, leaseDuration int, renewable bool) {
	c.mu.Lock()
	c.token = tok
	c.exp = time.Now().Add(time.Duration(leaseDuration) * time.Second)
	c.renew = renewable
	c.mu.Unlock()

	// The SDK carries the token on every request.
	if err := c.hc.SetToken(tok); err != nil {
		logger.Log.Warn("vault: SetToken failed: %s", err.Error())
	}
}

// keepAlive renews the token. When renewal is no longer possible (token
// non-renewable or lease expired), it re-logs in.
func (c *Client) keepAlive(ctx context.Context) {
	defer c.wg.Done()
	for {
		c.mu.RLock()
		tok := c.token
		// We track it from the last login. Simplification: if we got a token
		// and it's before expiry, assume renewable. The secret from renew-self
		// tells us the truth, but for AppRole tokens this is almost always true.
		renewable := time.Now().Before(c.exp)
		ttl := int(time.Until(c.exp).Seconds())
		c.mu.RUnlock()

		if tok == "" {
			time.Sleep(5 * time.Second)
			continue
		}

		if !renewable || ttl <= 0 {
			if err := c.loginWithRetries(ctx); err != nil {
				time.Sleep(5 * time.Second)
				continue
			}
			continue
		}

		// renew at 2/3 of TTL, with buffer
		wait := time.Duration(ttl)*time.Second*2/3 - renewBuffer
		if wait < time.Second {
			wait = time.Second
		}

		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}

		_, err := c.do(ctx, "POST", "/v1/auth/token/renew-self",
			map[string]any{"increment": 0})
		if err != nil {
			continue // will retry on next loop
		}
	}
}

// ---------------------------------------------------------------- public API

// Read GETs a path. Returns ErrNotFound on 404.
func (c *Client) Read(ctx context.Context, path string) (*Result, error) {
	return c.do(ctx, "GET", "/v1/"+path, nil)
}

// Write POSTs data to a path.
func (c *Client) Write(ctx context.Context, path string, data map[string]any) (*Result, error) {
	return c.do(ctx, "POST", "/v1/"+path, data)
}

// Delete removes a path.
func (c *Client) Delete(ctx context.Context, path string) error {
	_, err := c.do(ctx, "DELETE", "/v1/"+path, nil)
	return err
}

// List returns keys at a path (appends ?list=true).
func (c *Client) List(ctx context.Context, path string) ([]string, error) {
	r, err := c.do(ctx, "GET", "/v1/"+path+"?list=true", nil)
	if err != nil {
		return nil, err
	}
	keys, ok := r.Data["keys"].([]any)
	if !ok {
		return nil, fmt.Errorf("vault: list returned no keys")
	}
	out := make([]string, len(keys))
	for i, k := range keys {
		out[i] = k.(string)
	}
	return out, nil
}

// Token returns the current token string (for debugging).
func (c *Client) Token() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.token
}

// ---------------------------------------------------------------- http

// do routes through the official SDK instead of hand-rolled net/http. The SDK
// injects X-Vault-Token itself, so callers never touch headers.
func (c *Client) do(ctx context.Context, method, path string, body map[string]any) (*Result, error) {
	select {
	case <-c.alive:
		return nil, ErrStopped
	default:
	}

	var (
		resp *vault.Response[map[string]any]
		err  error
	)

	switch method {
	case "GET":
		resp, err = c.hc.Read(ctx, path)
	case "POST":
		resp, err = c.hc.Write(ctx, path, body) // body is already map[string]any
	case "DELETE":
		resp, err = c.hc.Delete(ctx, path)
	default:
		return nil, fmt.Errorf("vault: unsupported method %s", method)
	}

	if err != nil {
		if isNotFound(err) {
			return nil, ErrNotFound
		}
		logger.Log.Error("vault: %s %s failed: %s", method, path, err.Error())
		return nil, fmt.Errorf("vault %s %s: %w", method, path, err)
	}

	r := &Result{Data: map[string]any{}}
	if resp != nil {
		// Data is already the generic T — no .Decoded field.
		r.Data = resp.Data
		r.RequestID = resp.RequestID
		r.Warnings = resp.Warnings
		r.LeaseID = resp.LeaseID
		r.LeaseDuration = resp.LeaseDuration
		r.Renewable = resp.Renewable

		if resp.Auth != nil {
			a := resp.Auth
			r.Auth = &AuthInfo{
				ClientToken:   a.ClientToken,
				LeaseDuration: a.LeaseDuration,
				Renewable:     a.Renewable,
			}
			// Update token/expiry from any auth block (login, renew).
			if a.ClientToken != "" {
				c.setToken(a.ClientToken, a.LeaseDuration, a.Renewable)
			}
		}
	}

	logger.Log.Debug("vault: %s %s ok (request_id=%s)", method, path, r.RequestID)
	return r, nil
}

// isNotFound reports whether err is a Vault 404. The SDK surfaces status codes
// as *ResponseError rather than parsing the body.
func isNotFound(err error) bool {
	var re *vault.ResponseError
	if errors.As(err, &re) {
		return re.StatusCode == 404
	}
	return false
}

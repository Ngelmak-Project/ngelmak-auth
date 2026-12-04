package security

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"auth.ngelmak.org/config"
	"auth.ngelmak.org/internal/infra/secrets"
	"github.com/gofiber/fiber/v3"
	"github.com/golang-jwt/jwt/v5"
)

const (
	useAccess  = "access"
	useRefresh = "refresh"
)

var (
	ErrInvalid    = errors.New("invalid token")
	ErrWrongUse   = errors.New("wrong token use")
	ErrUnknownKey = errors.New("unknown signing key")
)

type Principal struct {
	ID          uint64
	Login       string
	FirstName   string
	LastName    string
	Email       string
	Authorities []Authority
	Scope       []string
	IssuedAt    time.Time
	ExpiresAt   time.Time
}

func (p *Principal) HasAuthority(role Authority) bool {
	for _, a := range p.Authorities {
		if a == role {
			return true
		}
	}
	return false
}

type claims struct {
	Login       string      `json:"login"`
	FirstName   string      `json:"firstName"`
	LastName    string      `json:"lastName"`
	Email       string      `json:"email"`
	Authorities []Authority `json:"authorities"`
	Scope       []string    `json:"scope,omitempty"`
	TokenUse    string      `json:"token_use"`
	jwt.RegisteredClaims
}

// signingKey is a key ID and secret pair, loaded from Vault.
type signingKey struct {
	id    string
	value []byte
}

type Signer struct {
	cfg config.JWTConfig
	key signingKey
}

// New reads the current signing key from Vault once, so a
// missing or unreachable secret fails at startup rather than on the first request.
func New(ctx context.Context, cfg *config.AppConfig, store *secrets.Store) (*Signer, error) {
	key, err := loadKey(ctx, store, cfg.JWT.JWTPath, "jwt-secret-key")
	if err != nil {
		return nil, err
	}
	return &Signer{cfg: cfg.JWT, key: key}, nil
}

// loadKey reads <prefix>_kid and <prefix>_key from the KV secret at path.
func loadKey(ctx context.Context, store *secrets.Store, path, key string) (signingKey, error) {
	id, err := store.KV(ctx, path, key)
	if err != nil {
		return signingKey{}, fmt.Errorf("jwt: %s key id: %w", key, err)
	}
	value, err := store.KV(ctx, path, key)
	if err != nil {
		return signingKey{}, fmt.Errorf("jwt: %s key: %w", key, err)
	}
	return signingKey{id: id, value: []byte(value)}, nil
}

func (s *Signer) IssueAccess(p *Principal) (string, error) {
	return s.issue(p, useAccess, s.cfg.AccessTTL)
}

func (s *Signer) IssueRefresh(p *Principal) (string, error) {
	return s.issue(p, useRefresh, s.cfg.RefreshTTL)
}

func (s *Signer) ParseAccess(raw string) (*Principal, error) {
	return s.parse(raw, useAccess)
}

func (s *Signer) ParseRefresh(raw string) (*Principal, error) {
	return s.parse(raw, useRefresh)
}

func (s *Signer) issue(p *Principal, use string, ttl time.Duration) (string, error) {
	if p == nil {
		return "", errors.New("token: principal is nil")
	}

	now := time.Now()
	t := jwt.NewWithClaims(jwt.SigningMethodHS256, claims{
		Login:       p.Login,
		FirstName:   p.FirstName,
		LastName:    p.LastName,
		Email:       p.Email,
		Authorities: p.Authorities,
		Scope:       p.Scope,
		TokenUse:    use,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   strconv.FormatUint(p.ID, 10),
			Issuer:    s.cfg.Issuer,
			Audience:  jwt.ClaimStrings{s.cfg.Audience},
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
		},
	})
	t.Header["kid"] = s.key.id

	signed, err := t.SignedString(s.key.value)
	if err != nil {
		return "", fmt.Errorf("token: sign: %w", err)
	}
	return signed, nil
}

func (s *Signer) parse(raw, want string) (*Principal, error) {
	c := &claims{}

	_, err := jwt.ParseWithClaims(raw, c, func(t *jwt.Token) (any, error) {
		kid, _ := t.Header["kid"].(string)
		switch kid {
		case s.key.id:
			return s.key.value, nil
		default:
			return nil, ErrUnknownKey
		}
	},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(s.cfg.Issuer),
		jwt.WithAudience(s.cfg.Audience),
		jwt.WithIssuedAt(),
		jwt.WithExpirationRequired(),
		jwt.WithTimeFunc(time.Now),
	)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	if c.TokenUse != want {
		return nil, ErrWrongUse
	}

	id, err := strconv.ParseUint(c.Subject, 10, 64)
	if err != nil || id <= 0 {
		return nil, fmt.Errorf("invalid principal id %w", err)
	}

	return &Principal{
		ID:          id,
		Login:       c.Login,
		FirstName:   c.FirstName,
		LastName:    c.LastName,
		Email:       c.Email,
		Authorities: c.Authorities,
		Scope:       c.Scope,
		IssuedAt:    toTime(c.IssuedAt),
		ExpiresAt:   toTime(c.ExpiresAt),
	}, nil
}

func toTime(d *jwt.NumericDate) time.Time {
	if d == nil {
		return time.Time{}
	}
	return d.Time
}

// Request helpers do not depend on the service, so they stay package-level.

type contextKey string

const principalKey contextKey = "auth.principal"

// Store puts the principal into the request context for downstream handlers.
func Store(c fiber.Ctx, p *Principal) {
	c.Locals(principalKey, p)
}

// FromContext returns the authenticated Principal, or nil if the request is unauthenticated.
func FromContext(c fiber.Ctx) *Principal {
	if p, ok := c.Locals(principalKey).(*Principal); ok {
		return p
	}
	return nil
}

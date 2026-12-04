package vault

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

// DBCreds is a database static credential set.
type DBCreds struct {
	Username       string
	Password       string
	RotationPeriod time.Duration // how often Vault rotates the password
	LastRotation   time.Time     // when Vault last rotated
	TTL            time.Duration // how long these creds are valid
}

// GetDBCreds reads static-creds for a role.
func (c *Client) GetDBCreds(ctx context.Context, role string) (*DBCreds, error) {
	r, err := c.Read(ctx, c.cfg.DbPath(role))
	if err != nil {
		return nil, err
	}
	return parseDBCreds(r)
}

func parseDBCreds(r *Result) (*DBCreds, error) {
	if r == nil || r.Data == nil {
		return nil, ErrNotFound
	}
	creds := &DBCreds{
		Username: r.Data["username"].(string),
		Password: r.Data["password"].(string),
	}

	// rotation_period: could be "24h", "86400", json.Number, float64
	if rp := r.Data["rotation_period"]; rp != nil {
		creds.RotationPeriod = parseDuration(rp)
	}

	if lr := r.Data["last_vault_rotation"]; lr != nil {
		if s, ok := lr.(string); ok && s != "" {
			creds.LastRotation, _ = time.Parse(time.RFC3339Nano, s)
		}
	}

	if ttl := r.Data["ttl"]; ttl != nil {
		creds.TTL = parseDuration(ttl)
	}

	return creds, nil
}

// parseDuration handles Vault's mixed duration formats.
func parseDuration(v any) time.Duration {
	switch x := v.(type) {
	case json.Number:
		n, _ := x.Int64()
		return time.Duration(n) * time.Second
	case float64:
		return time.Duration(x) * time.Second
	case int64:
		return time.Duration(x) * time.Second
	case string:
		if d, err := time.ParseDuration(x); err == nil {
			return d
		}
		if n, err := fmt.Sscanf(x, "%d", new(int64)); err == nil && n == 1 {
			// fallback: bare integer seconds
			if n, _ := fmt.Sscanf(x, "%d", new(int)); err == nil {
				return time.Duration(n) * time.Second
			}
		}
	}
	return 0
}

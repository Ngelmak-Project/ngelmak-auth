package vault

import (
	"context"
	"encoding/json"
)

// KVSecret is a KV v2 read result.
type KVSecret struct {
	RequestID     string
	LeaseID       string
	LeaseDuration int
	Renewable     bool
	CreatedAt     string
	UpdatedAt     string
	Version       int64
	Data          map[string]any // the actual key/value pairs
}

// GetKV reads a KV v2 secret at the given path.
// path is the secret name, e.g. "jjwt/prod".
func (c *Client) GetKV(ctx context.Context, path string) (*KVSecret, error) {
	r, err := c.Read(ctx, c.cfg.KvPath(path))
	if err != nil {
		return nil, err
	}
	return parseKV(r)
}

func parseKV(r *Result) (*KVSecret, error) {
	if r == nil || r.Data == nil {
		return nil, ErrNotFound
	}
	// KV v2: data is nested under "data".
	rawData, _ := r.Data["data"].(map[string]any)
	// metadata is nested under "metadata".
	rawMeta, _ := r.Data["metadata"].(map[string]any)

	s := &KVSecret{
		RequestID:     r.RequestID,
		LeaseID:       r.LeaseID,
		LeaseDuration: r.LeaseDuration,
		Renewable:     r.Renewable,
		Data:          rawData,
	}

	if rawMeta != nil {
		s.CreatedAt, _ = rawMeta["created_time"].(string)
		s.UpdatedAt, _ = rawMeta["updated_time"].(string)
		if v, ok := rawMeta["version"].(json.Number); ok {
			s.Version, _ = v.Int64()
		} else if v, ok := rawMeta["version"].(float64); ok {
			s.Version = int64(v)
		}
	}
	return s, nil
}

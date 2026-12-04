package vault

import (
	"context"
	"encoding/base64"
	"fmt"
)

// Encrypt encrypts plaintext with the transit engine.
func (c *Client) Encrypt(ctx context.Context, key string, plaintext []byte) (string, error) {
	r, err := c.Write(ctx, c.cfg.TransitEncrypt(key), map[string]any{
		"plaintext": base64.StdEncoding.EncodeToString(plaintext),
	})
	if err != nil {
		return "", err
	}
	ct, ok := r.Data["ciphertext"].(string)
	if !ok {
		return "", fmt.Errorf("vault: no ciphertext in response")
	}
	return ct, nil
}

// Decrypt decrypts ciphertext.
func (c *Client) Decrypt(ctx context.Context, key string, ciphertext string) ([]byte, error) {
	r, err := c.Write(ctx, c.cfg.TransitDecrypt(key), map[string]any{
		"ciphertext": ciphertext,
	})
	if err != nil {
		return nil, err
	}
	pt, ok := r.Data["plaintext"].(string)
	if !ok {
		return nil, fmt.Errorf("vault: no plaintext in response")
	}
	return base64.StdEncoding.DecodeString(pt)
}

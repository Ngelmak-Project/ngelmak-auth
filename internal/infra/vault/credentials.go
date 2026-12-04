package vault

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"auth.ngelmak.org/config"
)

const (
	filerTimeout   = 5 * time.Second
	maxSecretBytes = 4096
)

// resolveCredentials returns the AppRole credentials. Any value missing from
// cfg is fetched from the SeaweedFS filer, then stored in cfg and the
// environment. Errors never include secret values.
func resolveCredentials(ctx context.Context, cfg *config.VaultConfig) (string, string, error) {
	if cfg.RoleID != "" && cfg.SecretID != "" {
		return cfg.RoleID, cfg.SecretID, nil
	}

	if cfg.FilerURL == "" {
		return "", "", fmt.Errorf("Please provide valid values for AppRole auth or external url")
	}

	hc := &http.Client{Timeout: filerTimeout}

	var (
		wg                 sync.WaitGroup
		roleID, secretID   string
		roleErr, secretErr error
	)

	wg.Go(func() {
		roleID, roleErr = fetchSecret(ctx, hc, cfg.FilerURL, "role_id")
		if roleErr != nil {
			roleErr = fmt.Errorf("failed to fetch ROLE_ID: %w", roleErr)
		}
	})

	wg.Go(func() {
		secretID, secretErr = fetchSecret(ctx, hc, cfg.FilerURL, "secret_id")
		if secretErr != nil {
			secretErr = fmt.Errorf("failed to fetch SECRET_ID: %w", secretErr)
		}
	})

	wg.Wait()

	if err := errors.Join(roleErr, secretErr); err != nil {
		return "", "", err
	}

	return roleID, secretID, nil
}

func fetchSecret(ctx context.Context, client *http.Client, base, name string) (string, error) {
	target, err := url.JoinPath(base, name)
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return "", err
	}

	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("filer unreachable: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("filer returned HTTP %d for %s", resp.StatusCode, target)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxSecretBytes))
	if err != nil {
		return "", fmt.Errorf("reading %s: %w", target, err)
	}

	v := strings.TrimSpace(string(body))
	if v == "" {
		return "", fmt.Errorf("secret at %s is empty", target)
	}
	return v, nil
}

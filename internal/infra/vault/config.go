package vault

import (
	"time"

	"auth.ngelmak.org/config"
)

type Config struct {
	Address string
	RoleID  string
	Secret  string

	KVMount      string // default "secret"
	DBMount      string // default "database"
	TransitMount string // default "transit"
	TransitKey   string

	RequestTimeout time.Duration // default 30s
	RenewBuffer    time.Duration // default 30s
}

func (c *Config) normalize(config *config.VaultConfig) {
	if c.KVMount == "" {
		c.KVMount = "secret"
	}
	if c.DBMount == "" {
		c.DBMount = "database"
	}
	if c.TransitMount == "" {
		c.TransitMount = "transit"
	}
	if c.RequestTimeout <= 0 {
		c.RequestTimeout = 30 * time.Second
	}
	if c.RenewBuffer <= 0 {
		c.RenewBuffer = 30 * time.Second
	}
}

package infra

import (
	"auth.ngelmak.org/internal/infra/cache"
	"auth.ngelmak.org/internal/infra/db"
	"auth.ngelmak.org/internal/infra/secrets"
	"auth.ngelmak.org/internal/infra/vault"
	"github.com/google/wire"
)

var InfraProviderSet = wire.NewSet(
	db.New,
	cache.New,
	vault.New,
	secrets.New,
)

//go:build wireinject
// +build wireinject

package main

import (
	"context"

	"auth.ngelmak.org/config"
	"auth.ngelmak.org/internal/core"
	"auth.ngelmak.org/internal/handler"
	"auth.ngelmak.org/internal/infra"
	"auth.ngelmak.org/internal/security"
	"auth.ngelmak.org/internal/service"
	"github.com/google/wire"
)

func InitializeApp(ctx context.Context) (*core.App, error) {
	wire.Build(
		config.ConfigProviderSet,
		core.CoreProviderSet,
		infra.InfraProviderSet,
		service.ServiceProviderSet,
		handler.TransportProviderSet,
		security.JwtProviderSet,
	)
	return nil, nil
}

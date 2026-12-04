package core

import (
	"auth.ngelmak.org/config"
	"auth.ngelmak.org/internal/handler"
	"auth.ngelmak.org/internal/infra/db"
	"auth.ngelmak.org/internal/infra/vault"
	"github.com/gofiber/fiber/v3"
)

type App struct {
	Cfg    *config.AppConfig
	Engine *fiber.App
	Vault  *vault.Client
	DB     *db.Database
}

func NewApp(
	cfg *config.AppConfig,
	vc *vault.Client,
	handler *handler.HandlerModule,
	db *db.Database,
) (*App, error) {
	return &App{
		Cfg:    cfg,
		Vault:  vc,
		Engine: handler.Engine,
		DB:     db,
	}, nil
}

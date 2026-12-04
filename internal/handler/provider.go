package handler

import (
	"github.com/gofiber/fiber/v3"
	"github.com/google/wire"
)

type HandlerModule struct {
	Engine *fiber.App
}

func NewHandlerModule(
	engine *fiber.App,
	account *AccoutHandler,
	admin *AdminHandler,
	user *UserHandler,
) (*HandlerModule, error) {
	account.RegisterRoutes(engine)
	admin.RegisterRoutes(engine)
	user.RegisterRoutes(engine)

	return &HandlerModule{Engine: engine}, nil
}

var TransportProviderSet = wire.NewSet(
	NewAccoutHandler,
	NewAdminHandler,
	NewUserHandler,

	NewRouter,

	NewHandlerModule,
)

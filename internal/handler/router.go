package handler

import (
	"time"

	"auth.ngelmak.org/config"
	"auth.ngelmak.org/internal/middleware"

	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/cors"
	"github.com/gofiber/fiber/v3/middleware/limiter"
	"github.com/gofiber/fiber/v3/middleware/logger"
	"github.com/gofiber/fiber/v3/middleware/recover"
	"github.com/gofiber/fiber/v3/middleware/requestid"
)

func NewRouter(cfg *config.AppConfig) (*fiber.App, error) {
	engine := fiber.New(fiber.Config{
		AppName:              cfg.Name,
		ReadTimeout:          15 * time.Second,
		WriteTimeout:         30 * time.Second,
		IdleTimeout:          75 * time.Second,
		BodyLimit:            4 << 20, // 4 MiB
		Concurrency:          256 * 1024,
		ReduceMemoryUsage:    true,
		DisableFlashMessages: true,
		ServerHeader:         "",
		ProxyHeader:          "X-Real-IP", // set by the gateway
		TrustProxy:           true,        // without this, ProxyHeader is ignored
		TrustProxyConfig: fiber.TrustProxyConfig{
			Proxies: cfg.TrustedProxies, // e.g. []string{"10.1.0.20"}, the gateway's address only
		},
		StructValidator: &structValidator{validate: validator.New()},
		ErrorHandler:    middleware.ErrorHandler(nil),
	})

	// Global middleware — order matters
	engine.Use(logger.New())

	engine.Use(recover.New())
	engine.Use(requestid.New())
	engine.Use(limiter.New(limiter.Config{
		Max:        100,
		Expiration: 1 * time.Minute,
		KeyGenerator: func(c fiber.Ctx) string {
			return c.IP()
		},
		LimitReached: func(c fiber.Ctx) error {
			return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{
				"error": "too many requests",
			})
		},
	}))

	// CORS before auth so OPTIONS preflight passes without a token
	engine.Use(cors.New(cors.Config{
		AllowOrigins:     cfg.AllowOrigins,
		AllowCredentials: cfg.AllowCredentials,
		AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Authorization"},
	}))

	// Public routes (no auth required)
	engine.Get("/healthz", func(c fiber.Ctx) error { return c.SendString("ok") })
	engine.Get("/readyz", func(c fiber.Ctx) error { return c.SendString("ok") })

	return engine, nil
}

// structValidator adapts go-playground/validator to Fiber's StructValidator.
// Fiber calls Validate after binding a request into a struct, enforcing the
// `validate` tags on that struct.
type structValidator struct {
	validate *validator.Validate
}

// Validate runs the struct's validate tags and returns an error on failure.
//
// Common tags:
//
//	`validate:"required"`              field must be set and non-zero
//	`validate:"omitempty,email"`       optional, but must be an email if given
//	`validate:"min=3,max=50"`          string length or number range
//	`validate:"gte=0,lte=120"`         number bounds (>=, <=)
//	`validate:"oneof=active inactive"` value must be one of the listed values
//	`validate:"url"`                   must be a valid URL
//	`validate:"uuid4"`                 must be a UUID v4
//	`validate:"dive"`                  validates each element of a slice
func (v *structValidator) Validate(out any) error {
	return v.validate.Struct(out)
}

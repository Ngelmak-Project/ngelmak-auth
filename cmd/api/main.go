package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"
	"time"

	"auth.ngelmak.org/config"
	"auth.ngelmak.org/pkg/logger"
	"github.com/gofiber/fiber/v3"
)

func main() {
	os.Exit(run())
}

func run() int {
	logger.Init(logger.INFO)
	logger.Log.Info("Application started")

	// Cancelled on SIGTERM/SIGINT, so docker stop shuts down cleanly.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	app, err := InitializeApp(ctx)
	if err != nil {
		logger.Log.Error("init: %v", err)
		return 1
	}

	logger.PrintBanner(app.Cfg)
	logger.Log.Info("🚀 %s running on %s, %s", app.Cfg.Name, app.Cfg.Listen, app.Cfg.Env.String())

	lstnCfg := fiber.ListenConfig{
		DisableStartupMessage: true, // always hide the banner
	}

	if app.Cfg.Env == config.PROD {
		lstnCfg.EnablePrefork = false // TODO: confirm shared state is external before enabling
	}

	if app.Cfg.HasTLS() {
		lstnCfg.CertFile = app.Cfg.TLSCertFile
		lstnCfg.CertKeyFile = app.Cfg.TLSKeyFile
	} else {
		logger.Log.Warn("no TLS cert configured — serving plain HTTP (dev only)")
	}

	listenErr := make(chan error, 1)
	go func() {
		listenErr <- app.Engine.Listen(app.Cfg.Listen, lstnCfg)
	}()

	select {
	case <-ctx.Done():
		logger.Log.Info("shutdown signal received")
		return stopServer(app.Engine, listenErr, 10*time.Second)

	case <-app.Vault.Done():
		logger.Log.Error("vault service stopped: %v", app.Vault.Err())
		stopServer(app.Engine, listenErr, 2*time.Second)
		return 1

	case <-app.DB.Done():
		logger.Log.Error("database service stopped: %v", app.DB.Err())
		stopServer(app.Engine, listenErr, 2*time.Second)
		return 1

	case err := <-listenErr:
		if err != nil {
			logger.Log.Error("listen: %v", err)
			return 1
		}
		return 0
	}
}

// stopServer shuts Fiber down and waits for Listen to return.
// It returns 0 on a clean stop and 1 if either step fails.
func stopServer(engine *fiber.App, listenErr <-chan error, timeout time.Duration) int {
	code := 0

	if err := engine.ShutdownWithTimeout(timeout); err != nil {
		logger.Log.Error("shutdown: %v", err)
		code = 1
	}

	if err := <-listenErr; err != nil {
		logger.Log.Error("listen: %v", err)
		code = 1
	}

	return code
}

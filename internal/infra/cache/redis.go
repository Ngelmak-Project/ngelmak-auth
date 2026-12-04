// internal/infra/redis/provider.go
package cache

import (
	"context"
	"fmt"

	"auth.ngelmak.org/config"
	"auth.ngelmak.org/pkg/logger"
	"github.com/redis/go-redis/v9"
)

func New(cfg *config.AppConfig) *redis.Client {
	client := redis.NewClient(&redis.Options{
		Addr:         buildRedisURL(cfg.Redis.Host, cfg.Redis.Port),
		Password:     "",
		DB:           0,
		ReadTimeout:  cfg.Redis.ReadTimeout,
		WriteTimeout: cfg.Redis.WriteTimeout,
		PoolSize:     cfg.Redis.PoolSize,
	})

	// Log connection details
	logger.Log.Debug("redis: connecting to Redis at → %s (DB %d)", client.Options().Addr, client.Options().DB)

	// Use context.Background() for Ping
	if err := client.Ping(context.Background()).Err(); err != nil {
		logger.Log.Error("redis: connection failed: %v", err)
	} else {
		logger.Log.Debug("redis: connection established successfully")
	}

	return client
}

func buildRedisURL(host, port string) string {
	return fmt.Sprintf("%s:%s", host, port)
}

package db

import (
	"context"
	"errors"
	"time"

	"auth.ngelmak.org/pkg/logger"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

type Config struct {
	SlowThreshold             time.Duration
	IgnoreRecordNotFoundError bool
	ParameterizedQueries      bool
	Colorful                  bool
}

type GormLoggerAdapter struct {
	customLogger *logger.Logger
	config       Config
}

func NewGormLoggerAdapterWithConfig(l *logger.Logger, cfg Config) *GormLoggerAdapter {
	return &GormLoggerAdapter{
		customLogger: l,
		config:       cfg,
	}
}

func (a *GormLoggerAdapter) LogMode(level gormlogger.LogLevel) gormlogger.Interface {
	return a
}

func (a *GormLoggerAdapter) Info(ctx context.Context, msg string, data ...interface{}) {
	a.customLogger.Info(msg, data...)
}

func (a *GormLoggerAdapter) Warn(ctx context.Context, msg string, data ...interface{}) {
	a.customLogger.Warn(msg, data...)
}

func (a *GormLoggerAdapter) Error(ctx context.Context, msg string, data ...interface{}) {
	a.customLogger.Error(msg, data...)
}

func (a *GormLoggerAdapter) Trace(ctx context.Context, begin time.Time, fc func() (string, int64), err error) {
	elapsed := time.Since(begin)
	sql, _ := fc()

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return
		}
		a.customLogger.Error("%s [%s]\n\t%s;", err.Error(), elapsed, sql)
		return
	}

	// Optional: warn on slow queries
	if elapsed > 500*time.Millisecond {
		a.customLogger.Warn("slow query [%s]\n\t%s;", elapsed, sql)
	}
}

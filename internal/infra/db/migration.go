package db

import (
	"context"

	"auth.ngelmak.org/internal/model"
	"auth.ngelmak.org/pkg/logger"
)

// runMigrations executes all database schema migrations.
func (d *Database) runMigrations(ctx context.Context, forceMigration bool) {
	logger.Log.Debug("DB: running migrations")

	if err := d.GORM().AutoMigrate(
		&model.AdminAuditLog{},
		&model.Authority{},
		&model.AuthorityRequest{},
		&model.ContactMessage{},
		&model.Donation{},
		&model.RefreshToken{},
		&model.User{},
	); err != nil {
		logger.Log.Error("DB: migration failed: %v", err)
		d.migration <- err
	}

	// if err := d.scheduleReindexing(forceMigration); err != nil {
	// 	logger.Log.Error("DB: migration failed: %v", err)
	// 	d.migration <- err
	// 	return
	// }

	logger.Log.Debug("📦 DB: migrations applied successfully")
	d.migration <- nil
}

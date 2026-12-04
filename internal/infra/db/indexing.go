package db

import (
	"fmt"
	"time"

	"auth.ngelmak.org/pkg/logger"
	"github.com/go-co-op/gocron/v2"
)

// scheduleReindexing starts a weekly reindex job with distributed locking
// If forceMigration is true, it runs immediately and skips scheduling
func (d *Database) scheduleReindexing(forceMigration bool) error {
	if forceMigration {
		logger.Log.Debug("Force migration flag set, running reindex immediately")
		if err := d.reindexWithLock(); err != nil {
			return fmt.Errorf("force migration failed: %w", err)
		}
		logger.Log.Debug("✅ Force migration completed successfully")
		return nil
	}

	scheduler, err := gocron.NewScheduler()
	if err != nil {
		return fmt.Errorf("failed to create scheduler: %w", err)
	}

	// Run every Sunday at 4 AM using cron expression
	_, err = scheduler.NewJob(
		gocron.CronJob("0 4 * * 0", false),
		gocron.NewTask(func() {
			if err := d.reindexWithLock(); err != nil {
				logger.Log.Error("Reindex failed", "error", err)
			}
		}),
	)
	if err != nil {
		return fmt.Errorf("failed to create reindex job: %w", err)
	}

	// Start scheduler in a goroutine
	go func() {
		scheduler.Start()
	}()

	logger.Log.Debug("Reindex scheduler started (weekly on Sunday at 02:00)")
	return nil
}

// reindexWithLock acquires a distributed lock before reindexing
func (d *Database) reindexWithLock() error {
	lockName := "db_reindex"

	// Try to acquire lock
	acquired, err := d.acquireDistributedLock(lockName)
	if err != nil {
		return fmt.Errorf("lock acquisition failed: %w", err)
	}

	if !acquired {
		logger.Log.Debug("Reindex already running on another instance, skipping")
		return nil
	}

	defer d.releaseDistributedLock(lockName)

	logger.Log.Debug("Starting reindex...")
	start := time.Now()

	// if err := d.runMigrations(); err != nil {
	// 	return fmt.Errorf("reindex migrations failed: %w", err)
	// }

	duration := time.Since(start)
	logger.Log.Debug("Reindex completed (duration: %v)", duration.String())
	return nil
}

// acquireDistributedLock attempts to acquire a lock in the database (PostgreSQL)
func (d *Database) acquireDistributedLock(lockName string) (bool, error) {
	var locked bool
	result := d.GORM().Raw(
		"SELECT pg_try_advisory_lock(hashtext(?))",
		lockName,
	).Scan(&locked)

	return locked, result.Error
}

// releaseDistributedLock releases the lock
func (d *Database) releaseDistributedLock(lockName string) error {
	return d.GORM().Exec(
		"SELECT pg_advisory_unlock(hashtext(?))",
		lockName,
	).Error
}

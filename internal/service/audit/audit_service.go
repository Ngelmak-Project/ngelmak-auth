package audit

import (
	"errors"
	"fmt"

	"auth.ngelmak.org/internal/model"
	"gorm.io/gorm"
)

// RecordAudit writes an audit entry. Pass the transaction (tx) that performs the
// change so the audit row is committed or rolled back together with it.
func RecordAudit(tx *gorm.DB, entry model.AuditEntry) error {
	if entry.AdminID == 0 {
		return errors.New("audit: admin id is required")
	}
	if entry.EntityType == "" || entry.EntityKey == "" {
		return errors.New("audit: entity type and key are required")
	}
	if entry.Action == "" {
		return errors.New("audit: action is required")
	}

	row := model.AdminAuditLog{
		AdminID:      entry.AdminID,
		EntityType:   entry.EntityType,
		EntityKey:    entry.EntityKey,
		TargetUserID: entry.TargetUserID,
		Action:       entry.Action,
		Reason:       entry.Reason,
		Before:       entry.Before,
		After:        entry.After,
	}

	if err := tx.Create(&row).Error; err != nil {
		return fmt.Errorf("audit: failed to record %s on %s: %w", entry.Action, entry.EntityKey, err)
	}
	return nil
}

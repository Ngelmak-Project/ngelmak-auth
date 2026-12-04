package model

import (
	"errors"
	"strings"

	"gorm.io/gorm"
)

// Authority is a string-keyed entity (name is the primary key).
type Authority struct {
	Name string `gorm:"primaryKey;type:varchar(50);not null" json:"name"`
}

func (a *Authority) CreateIfNotExists(db *gorm.DB) error {
	return db.Where("name = ?", a.Name).FirstOrCreate(a).Error
}

// Validate checks that the authority has a usable name.
func (a *Authority) Validate() error {
	if strings.TrimSpace(a.Name) == "" {
		return errors.New("authority name must not be empty")
	}
	return nil
}

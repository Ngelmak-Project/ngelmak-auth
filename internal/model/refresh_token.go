package model

import (
	"time"
)

type RefreshToken struct {
	ID uint64 `gorm:"primaryKey" json:"id"`

	Token     string    `gorm:"not null;uniqueIndex;type:varchar(500)" json:"token"`
	Revoked   bool      `gorm:"not null;default:false" json:"revoked"`
	ExpiresAt time.Time `gorm:"not null" json:"expiresAt"`

	UserID uint64 `json:"-"`
	User   *User  `gorm:"constraint:OnDelete:CASCADE" json:"user,omitempty"`

	// Metadata
	CreatedAt time.Time `gorm:"autoCreateTime" json:"createdAt"`
	UpdatedAt time.Time `gorm:"autoUpdateTime" json:"updatedAt"`
}

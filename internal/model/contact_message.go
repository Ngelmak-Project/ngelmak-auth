package model

import (
	"time"
)

// ContactStatus for contact form messages.
type ContactStatus string

const (
	ContactNew        ContactStatus = "NEW"
	ContactInProgress ContactStatus = "IN_PROGRESS"
	ContactClosed     ContactStatus = "CLOSED"
)

type ContactMessage struct {
	ID uint `gorm:"primaryKey" json:"id"`

	Name    string        `gorm:"type:varchar(100)" json:"name,omitempty"`
	Email   string        `gorm:"type:varchar(254)" json:"email,omitempty"`
	Subject string        `gorm:"not null;type:varchar(255)" json:"subject"`
	Message string        `gorm:"not null;type:varchar(1000)" json:"message"`
	Status  ContactStatus `gorm:"type:varchar(20)" json:"status"`

	// Metadata
	SentAt time.Time `gorm:"autoCreateTime" json:"sentAt,omitempty"`
}

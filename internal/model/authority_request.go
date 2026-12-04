package model

import (
	"time"
)

// RequestStatus for authority requests.
type RequestStatus string

const (
	ReqPending  RequestStatus = "PENDING"
	ReqApproved RequestStatus = "APPROVED"
	ReqRejected RequestStatus = "REJECTED"
)

type AuthorityRequest struct {
	ID uint64 `gorm:"primaryKey" json:"id"`

	Motivation     string        `gorm:"type:varchar(500)" json:"motivation"`
	DecisionReason string        `gorm:"type:varchar(500)" json:"decisionReason,omitempty"`
	Status         RequestStatus `gorm:"type:varchar(20)" json:"status"`

	UserID uint64 `json:"-"`
	User   *User  `gorm:"constraint:OnDelete:SET NULL" json:"user"`

	DecidedByID *uint64 `json:"-"`
	DecidedBy   *User   `gorm:"constraint:OnDelete:SET NULL" json:"decidedBy"`

	// Required
	AuthorityID uint64    `json:"-"`
	Authority   Authority `gorm:"constraint:OnDelete:CASCADE" json:"authority"`

	// Metadata
	RequestedAt time.Time `gorm:"autoCreateTime" json:"requestedAt"`
	UpdatedAt   time.Time `gorm:"autoUpdateTime" json:"updatedAt"`
}

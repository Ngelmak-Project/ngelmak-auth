package model

import (
	"time"
)

// EntityType identifies which kind of record an audit entry refers to.
type EntityType string

const (
	EntityUser          EntityType = "user"
	EntityAuthority     EntityType = "authority"
	EntityUserAuthority EntityType = "user_authority"
)

// AdminAction describes what an admin did.
type AdminAction string

const (
	Created   AdminAction = "created"
	Updated   AdminAction = "updated"
	Deleted   AdminAction = "deleted"
	Approved  AdminAction = "approved"
	Rejected  AdminAction = "rejected"
	Revoked   AdminAction = "revoked"
	Blocked   AdminAction = "blocked"
	Unblocked AdminAction = "unblocked"
)

type AdminAuditLog struct {
	ID uint64 `gorm:"primaryKey" json:"id"`

	AdminID      uint64      `gorm:"index;not null" json:"adminId"`
	EntityType   EntityType  `gorm:"type:varchar(50);index:idx_audit_entity" json:"entityType"`
	EntityKey    string      `gorm:"type:varchar(255);index:idx_audit_entity" json:"entityKey"`
	TargetUserID *uint64     `gorm:"index" json:"targetUserId,omitempty"`
	Action       AdminAction `gorm:"type:varchar(100);index" json:"action"`
	Reason       string      `gorm:"type:text" json:"reason"`
	Before       *string     `gorm:"type:json" json:"before,omitempty"`
	After        *string     `gorm:"type:json" json:"after,omitempty"`

	CreatedAt time.Time `gorm:"autoCreateTime;index" json:"createdAt"`
}

// AuditEntry holds the inputs for recording one admin action.
type AuditEntry struct {
	AdminID      uint64
	EntityType   EntityType
	EntityKey    string
	TargetUserID *uint64
	Action       AdminAction
	Reason       string
	Before       *string
	After        *string
}

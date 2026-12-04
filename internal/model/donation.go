package model

import (
	"time"
)

type Donation struct {
	ID uint64 `gorm:"primaryKey" json:"id"`

	Name        string  `gorm:"type:varchar(100)" json:"name,omitempty"`
	Message     string  `gorm:"type:varchar(1000)" json:"message,omitempty"`
	Amount      float32 `gorm:"not null" json:"amount"`
	IsAnonymous bool    `gorm:"default:true" json:"isAnonymous"`

	CreatedAt time.Time `gorm:"autoCreateTime" json:"createdAt"`
}

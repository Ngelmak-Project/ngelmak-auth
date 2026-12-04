package model

import (
	"strings"
	"time"

	"gorm.io/gorm"
)

// DocType represents the kind of identity document.
type DocType string

const (
	DocTypePassport      DocType = "PASSPORT"
	DocTypeIDCard        DocType = "ID_CARD"
	DocTypeDriverLicense DocType = "DRIVER_LICENSE"
	DocTypeOther         DocType = "OTHER"
)

// CertificationStatus tracks document verification state.
type CertificationStatus string

const (
	CertNotRequested CertificationStatus = "NOT_REQUESTED"
	CertPending      CertificationStatus = "PENDING"
	CertApproved     CertificationStatus = "APPROVED"
	CertRejected     CertificationStatus = "REJECTED"
)

type User struct {
	ID uint64 `gorm:"primaryKey" json:"id"`

	Login        string `gorm:"not null;uniqueIndex;type:varchar(50)" json:"login"`
	Email        string `gorm:"not null;uniqueIndex;type:varchar(254)" json:"email"`
	PasswordHash string `gorm:"not null;type:varchar(60)" json:"-"`

	FirstName       string `gorm:"type:varchar(50)" json:"firstName,omitempty"`
	LastName        string `gorm:"type:varchar(50)" json:"lastName,omitempty"`
	Timezone        string `gorm:"type:varchar(50)" json:"timezone,omitempty"`
	LangKey         string `gorm:"size:5" json:"langKey"`
	DarkModeEnabled bool   `gorm:"default:false" json:"darkModeEnabled"`

	Activated      bool       `gorm:"not null;default:false" json:"activated"`
	ActivationKey  *string    `gorm:"type:varchar(20)" json:"-"`
	ActivationDate *time.Time `json:"-"`

	ResetKey  *string    `gorm:"type:varchar(20)" json:"-"`
	ResetDate *time.Time `json:"-"`

	ImageURL string `gorm:"type:varchar(256)" json:"imageUrl,omitempty"`

	CertifiedDate       *time.Time          `json:"-"`
	CertificationStatus CertificationStatus `gorm:"type:varchar(20)" json:"certificationStatus"`

	DocType   *DocType `gorm:"type:varchar(20)" json:"docType,omitempty"`
	DocIDHash *string  `gorm:"type:varchar(60)" json:"-"`

	Authorities []*Authority `gorm:"many2many:user_authorities;" json:"authorities,omitempty"`

	// Admin field
	Blocked bool `gorm:"not null;default:false" json:"blocked"`

	// Metadata
	CreatedAt time.Time      `json:"createdAt" gorm:"autoCreateTime"`
	UpdatedAt time.Time      `json:"updatedAt" gorm:"autoUpdateTime"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
}

// BeforeCreate lowercases login on insert.
func (u *User) BeforeCreate(tx *gorm.DB) error {
	u.Login = strings.ToLower(u.Login)
	return nil
}

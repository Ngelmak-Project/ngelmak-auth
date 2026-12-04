package dto

import (
	"time"

	"auth.ngelmak.org/internal/model"
)

type UserDTO struct {
	Login               string    `json:"login"`
	FirstName           string    `json:"firstName"`
	LastName            string    `json:"lastName"`
	Email               string    `json:"email"`
	IsActivated         bool      `json:"isActivated"`
	LangKey             string    `json:"langKey"`
	DarkModeEnabled     bool      `json:"darkModeEnabled"`
	CreatedDate         time.Time `json:"createdDate"`
	CertificationStatus string    `json:"certificationStatus"`
	Authorities         []string  `json:"authorities"`
}

type ActiveUserDTO struct {
	ID     uint64 `json:"id" validate:"required"`
	Active bool   `json:"isActive" validate:"required"`
}

type LoginRequestDTO struct {
	Login      string `json:"login" validate:"required,min=3,max=50"`
	Password   string `json:"password" validate:"required,min=5,max=100"`
	RememberMe bool   `json:"rememberMe"`
	IsMobile   bool   `json:"isMobile"`
}

type LoginResponseDTO struct {
	AccessToken           string    `json:"accessToken"`
	RefreshToken          string    `json:"refreshToken"`
	RefreshTokenExpiresAt time.Time `json:"refreshTokenExpiresAt"`
}

type RefreshRequestDTO struct {
	RefreshToken string `json:"refreshToken"`
}

type RegisterRequestDTO struct {
	Email           string `json:"email" validate:"required,min=4,max=50"`
	Login           string `json:"login" validate:"required,min=4,max=50"`
	Password        string `json:"password" validate:"required,min=8,max=20"`
	LangKey         string `json:"langKey" validate:"max=50"`
	DarkModeEnabled bool   `json:"darkModeEnabled"`
}

type PasswordChangeDTO struct {
	CurrentPassword string `json:"currentPassword"`
	NewPassword     string `json:"newPassword"`
}

type EmailUpdateDTO struct {
	Email string `json:"email" validate:"required"`
}

type LoginUpdateDTO struct {
	Login string `json:"login" validate:"required"`
}

type AccessApprovalDTO struct {
	AuthorityName string `json:"authorityName" validate:"required"`
	Motivation    string `json:"motivation"`
}

type ContactRequestDTO struct {
	Name    string `json:"name" validate:"required"`
	Email   string `json:"email" validate:"required,email"`
	Subject string `json:"subject" validate:"required"`
	Message string `json:"message" validate:"required"`
}

type GrantAuthorityDTO struct {
	ID             uint64   `json:"id" validate:"required"`
	AuthorityNames []string `json:"authorityNames" validate:"required,min=1"`
	Reason         string   `json:"reason"`
}

type BlockUserDTO struct {
	ID          uint64        `json:"id" validate:"required"`
	Duration    time.Duration `json:"duration"`
	Reason      string        `json:"reason"`
	ContentType string        `json:"contentType"`
	AppealID    uint64        `json:"appealId"`
}

type ContactMessageDTO struct {
	ID        uint64 `json:"id"`
	Name      string `json:"name"`
	Email     string `json:"email"`
	Subject   string `json:"subject"`
	Message   string `json:"message"`
	Status    string `json:"status"`
	CreatedAt string `json:"createdAt"`
}

type DonationStatsDTO struct {
	TotalAmount     float32 `json:"totalAmount"`
	Count           int     `json:"count"`
	AverageAmount   float32 `json:"averageAmount"`
	LastDonationAmt float32 `json:"lastDonationAmount"`
}

type AuthenticationResponse struct {
	UserID                uint64    `json:"userId"`
	AccessToken           string    `json:"accessToken"`
	RefreshToken          string    `json:"refreshToken"`
	ExpiresAt             time.Time `json:"expiresAt"`
	RefreshTokenExpiresAt time.Time `json:"refreshTokenExpiresAt"`
}

type DonationDTO struct {
	Name        string  `json:"name,omitempty"`
	Message     string  `json:"message,omitempty"`
	Amount      float32 `json:"amount"`
	IsAnonymous bool    `json:"isAnonymous"`
}

type AuthorityRequestDecisionDTO struct {
	ID      uint64 `json:"id" validate:"required"`
	Approve bool   `json:"approve"`
	Reason  string `json:"reason"`
}

type EmailRequestDTO struct {
	Email string `json:"email" validate:"required,email"`
}

type PasswordResetFinishDTO struct {
	Key         string `json:"key" validate:"required"`
	NewPassword string `json:"newPassword" validate:"required,min=8"`
}

type SortDTO struct {
	Key       string `json:"key"`
	Direction string `json:"direction"`
}

type PageDTO[T any] struct {
	Content []*T  `json:"content"`
	Total   int64 `json:"total"`
	Page    int   `json:"page"`
	Size    int   `json:"size"`
}

type ErrorResponse struct {
	ErrorCode string `json:"errorCode"`
	Message   string `json:"message"`
	Timestamp int64  `json:"timestamp"`
}

// ------------------

type UserUpdateDTO struct {
	FirstName       *string `json:"firstName" validate:"max=50"`
	LastName        *string `json:"lastName" validate:"max=50"`
	LangKey         *string `json:"langKey" validate:"max=50"`
	Timezone        *string `json:"timezone,omitempty" validate:"max=50"`
	DarkModeEnabled *bool   `json:"darkModeEnabled" validate:"max=50"`
}

type AuthorityRequestDTO struct {
	ID         uint       `json:"id"`
	Authority  string     `json:"authority"`
	Motivation string     `json:"motivation"`
	Status     string     `json:"status"`
	DecidedAt  *time.Time `json:"decidedAt"`
	CreatedAt  time.Time  `json:"createdAt"`
}

type CertificationDTO struct {
	ID                uint64        `json:"id" validate:"required"`
	DocType           model.DocType `json:"docType" validate:"required"`
	DocIdentification string        `json:"docIdentification" validate:"required"`
	Reason            string        `json:"reason" validate:"required"`
}

type CertificationWithdrawalDTO struct {
	ID     uint64 `json:"id" validate:"required"`
	Reason string `json:"reason" validate:"required"`
}

// For GET /?page=1&pageSize=20
type Pagination struct {
	Page     int `form:"page,default=1"`
	PageSize int `form:"pageSize,default=20"`
}

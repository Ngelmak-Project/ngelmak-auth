package service

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// Error Definitions

var (
	ErrInvalidLogin             = errors.New("Invalid login")
	ErrLoginAlreadyUsed         = errors.New("login already in use")
	ErrEmailAlreadyUsed         = errors.New("email already registered")
	ErrInvalidCurrentPass       = errors.New("invalid current password")
	ErrAuthorityNotFound        = errors.New("authority not found")
	ErrAuthorityRequestNotFound = errors.New("authority request not found")
	ErrContactMessageNotFound   = errors.New("contact message not found")
	ErrUserNotFound             = errors.New("user not found")
	ErrUserNotActivated         = errors.New("user account not activated")
	ErrUserBlocked              = errors.New("user account is blocked")
	ErrUserAlreadyActivated     = errors.New("user already activated")
	ErrInvalidCredentials       = errors.New("invalid credentials")
	ErrTokenInvalid             = errors.New("invalid or expired token")
)

// --- Constants ---

const (
	ActivationTTL   = 5 * 24 * time.Hour  // 5 days
	ResetKeyTTL     = 30 * time.Minute    // 30 minutes
	DefaultTokenTTL = 7 * 24 * time.Hour  // 7 days
	RememberMeTTL   = 30 * 24 * time.Hour // 30 days
)

var loginRegex = regexp.MustCompile("^(?:[a-zA-Z0-9!$&*+=?^_`{|}~.-]+@[a-zA-Z0-9-]+(?:\\.[a-zA-Z0-9-]+)*|[_.@A-Za-z0-9-]+)$")

// generateRandomKey produces a URL-safe random string (like RandomUtil.generateKey()).
func generateRandomKey() string {
	b := make([]byte, 15) // ~20 chars base64
	if _, err := rand.Read(b); err != nil {
		// In production, handle this properly or panic at startup
		panic(fmt.Sprintf("crypto/rand failed: %v", err))
	}
	return base64.URLEncoding.EncodeToString(b)
}

// hashPassword wraps bcrypt so you can swap encoders later.
func hashPassword(plain string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(plain), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("failed to hash password: %w", err)
	}
	return string(hash), nil
}

// checkPassword compares a plaintext password against a bcrypt hash.
func checkPassword(plain, hashed string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hashed), []byte(plain)) == nil
}

func validateLogin(raw string) (string, error) {
	login := strings.TrimSpace(strings.ToLower(raw))
	if !loginRegex.MatchString(login) {
		return "", ErrInvalidLogin
	}
	return login, nil
}

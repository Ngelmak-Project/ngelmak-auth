package service

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"auth.ngelmak.org/internal/dto"
	"auth.ngelmak.org/internal/infra/db"
	"auth.ngelmak.org/internal/model"
	"auth.ngelmak.org/internal/security"
	"auth.ngelmak.org/pkg/logger"
	"github.com/gofiber/fiber/v3"
	"gorm.io/gorm"
)

type AccountService struct {
	db     *db.Database
	signer *security.Signer
}

func NewAccountService(
	db *db.Database,
	signer *security.Signer,
) *AccountService {
	return &AccountService{db, signer}
}

// Register creates a new inactive user with an activation key.
func (s *AccountService) Register(ctx fiber.Ctx, dto dto.RegisterRequestDTO) (*model.User, error) {
	logger.Log.Debug("Request to register a new User: login=%s email=%s", dto.Login, dto.Email)

	// Check login uniqueness
	login := strings.TrimSpace(strings.ToLower(dto.Login))
	if !loginRegex.MatchString(login) {
		return nil, ErrInvalidLogin
	}
	var count int64
	if err := s.db.GORM().WithContext(ctx).Model(&model.User{}).Where("LOWER(login) = ?", login).Count(&count).Error; err != nil {
		return nil, fmt.Errorf("db error checking login: %w", err)
	}
	if count > 0 {
		return nil, ErrLoginAlreadyUsed
	}

	// Check email uniqueness
	email := strings.TrimSpace(strings.ToLower(dto.Email))
	if err := s.db.GORM().WithContext(ctx).Model(&model.User{}).Where("LOWER(email) = ?", email).Count(&count).Error; err != nil {
		return nil, fmt.Errorf("db error checking email: %w", err)
	}
	if count > 0 {
		return nil, ErrEmailAlreadyUsed
	}

	hashedPwd, err := hashPassword(dto.Password)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	actKey := generateRandomKey()

	user := &model.User{
		Login:           login,
		Email:           email,
		PasswordHash:    hashedPwd,
		LangKey:         dto.LangKey,
		DarkModeEnabled: dto.DarkModeEnabled,
		Activated:       false,
		ActivationKey:   &actKey,
		ActivationDate:  &now,
		CreatedAt:       now,
		Authorities:     []*model.Authority{{Name: security.Admin.String()}},
	}

	// GORM will auto-create the join-table rows for Authorities on Create
	if err := s.db.GORM().WithContext(ctx).Create(user).Error; err != nil {
		return nil, fmt.Errorf("failed to save user: %w", err)
	}

	logger.Log.Debug("Created User id=%d with activation key=%s", user.ID, actKey)
	return user, nil
}

// Login validates credentials and issues access + refresh tokens.
// Returns nil, ErrInvalidCredentials when auth fails (mirrors Optional.empty()).
func (s *AccountService) Login(
	ctx fiber.Ctx, req *dto.LoginRequestDTO,
) (*dto.AuthenticationResponse, error) {
	logger.Log.Debug("Authenticating user: %s", req.Login)

	type loginRow struct {
		*model.User
		AuthName *string `gorm:"column:auth_name"`
	}

	login := strings.ToLower(req.Login)
	var rows []loginRow
	err := s.db.GORM().WithContext(ctx).Model(&model.User{}).
		Select("users.*, a.name AS auth_name").
		Joins("LEFT JOIN user_authorities ua ON ua.user_id = users.id").
		Joins("LEFT JOIN authorities a ON a.name = ua.authority_name").
		Where("users.deleted_at IS NULL").
		Where("LOWER(users.email) = ? OR LOWER(users.login) = ?", login, login).
		Order("users.id").
		Find(&rows).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrInvalidCredentials
	}
	if err != nil {
		return nil, fmt.Errorf("db error during auth: %w", err)
	}

	user := rows[0].User
	user.Authorities = nil
	for _, r := range rows {
		if r.AuthName != nil {
			user.Authorities = append(user.Authorities, &model.Authority{Name: *r.AuthName})
		}
	}

	if !user.Activated {
		return nil, ErrUserNotActivated
	}
	if user.Blocked {
		return nil, ErrUserBlocked
	}
	if !checkPassword(req.Password, user.PasswordHash) {
		return nil, ErrInvalidCredentials
	}

	accessToken, err := s.createAccessToken(user)
	if err != nil {
		return nil, fmt.Errorf("failed to generate access token: %w", err)
	}

	ttl := DefaultTokenTTL
	if req.RememberMe {
		ttl = RememberMeTTL
	}

	refreshToken, err := s.createRefreshToken(ctx, user, ttl)
	if err != nil {
		return nil, err
	}

	return &dto.AuthenticationResponse{
		UserID:                user.ID,
		AccessToken:           accessToken,
		RefreshToken:          refreshToken.Token,
		RefreshTokenExpiresAt: refreshToken.ExpiresAt,
	}, nil
}

func (s *AccountService) createAccessToken(user *model.User) (string, error) {
	authorities := make([]security.Authority, len(user.Authorities))
	for i, auth := range user.Authorities {
		value, err := security.ParseAuthority(auth.Name)
		if err != nil {
			return "", err
		}
		authorities[i] = value
	}

	now := time.Now()

	return s.signer.IssueAccess(&security.Principal{
		ID:          user.ID,
		Login:       user.Login,
		FirstName:   user.FirstName,
		LastName:    user.LastName,
		Email:       user.Email,
		Authorities: authorities,
		Scope:       []string{},
		IssuedAt:    now,
		ExpiresAt:   now.Add(24 * time.Hour),
	})
}

// createRefreshToken persists a new refresh token for the given user.
func (s *AccountService) createRefreshToken(
	ctx fiber.Ctx,
	user *model.User,
	ttl time.Duration,
) (*model.RefreshToken, error) {
	tokenStr := generateRandomKey() + generateRandomKey() // longer token
	rt := &model.RefreshToken{
		Token:     tokenStr,
		ExpiresAt: time.Now().Add(ttl),
		UserID:    user.ID,
	}
	if err := s.db.GORM().WithContext(ctx).Create(rt).Error; err != nil {
		return nil, fmt.Errorf("failed to save refresh token: %w", err)
	}
	return rt, nil
}

// RotateRefreshToken revokes the old token and issues a new one atomically.
func (s *AccountService) rotateRefreshToken(ctx fiber.Ctx, oldTokenStr string, newTTL time.Duration) (*model.RefreshToken, error) {
	var oldRT model.RefreshToken
	err := s.db.GORM().WithContext(ctx).
		Where("token = ? AND expires_at > ? AND revoked = false", oldTokenStr, time.Now()).
		First(&oldRT).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrTokenInvalid
	}
	if err != nil {
		return nil, fmt.Errorf("db error rotating token: %w", err)
	}

	// Revoke old + create new in a transaction
	var newRT *model.RefreshToken
	err = s.db.GORM().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&oldRT).Update("revoked", true).Error; err != nil {
			return err
		}
		newRT = &model.RefreshToken{
			Token:     generateRandomKey() + generateRandomKey(),
			ExpiresAt: time.Now().Add(newTTL),
			UserID:    oldRT.UserID,
		}
		return tx.Create(newRT).Error
	})
	if err != nil {
		return nil, fmt.Errorf("token rotation failed: %w", err)
	}
	return newRT, nil
}

// RefreshToken exchanges a valid refresh token for a new access + refresh pair.
func (s *AccountService) RefreshToken(ctx fiber.Ctx, refreshTokenStr string) (*dto.AuthenticationResponse, error) {
	logger.Log.Debug("Refreshing token for user")

	rt, err := s.rotateRefreshToken(ctx, refreshTokenStr, DefaultTokenTTL)
	if err != nil {
		return nil, err
	}

	var user model.User
	if err := s.db.GORM().WithContext(ctx).
		First(&user, rt.UserID).Error; err != nil {
		return nil, ErrUserNotFound
	}

	accessToken, err := s.createAccessToken(&user)
	if err != nil {
		return nil, fmt.Errorf("failed to generate access token: %w", err)
	}

	return &dto.AuthenticationResponse{
		UserID:       user.ID,
		AccessToken:  accessToken,
		RefreshToken: rt.Token,
	}, nil
}

// RevokeRefreshTokens marks a refresh token as revoked.
func (s *AccountService) RevokeRefreshTokens(ctx fiber.Ctx, refreshTokenStr string) error {
	logger.Log.Debug("Revoking refresh token")

	if err := s.db.GORM().WithContext(ctx).Model(&model.RefreshToken{}).
		Where("token = ?", refreshTokenStr).Update("revoked", true).Error; err != nil {
		return fmt.Errorf("failed to revoke token: %w", err)
	}

	return nil
}

// Activate activates a user if the key exists and hasn't expired.
func (s *AccountService) Activate(ctx fiber.Ctx, key string) (*model.User, error) {
	logger.Log.Debug("Activating user with key %s", key)

	var user model.User
	err := s.db.GORM().WithContext(ctx).Where("activation_key = ?", key).First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrUserNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("db error: %w", err)
	}

	// Validate key freshness (5 days)
	if user.ActivationDate == nil || time.Since(*user.ActivationDate) > ActivationTTL {
		return nil, ErrUserNotFound
	}

	user.Activated = true
	user.ActivationKey = nil
	user.ActivationDate = nil

	if err := s.db.GORM().WithContext(ctx).
		Select("Activated",
			"ActivationKey",
			"ActivationDate").
		Updates(&user).Error; err != nil {
		return nil, fmt.Errorf("failed to activate user: %w", err)
	}

	logger.Log.Debug("Activated user id=%d", user.ID)
	return &user, nil
}

// ResendActivation returns the user with a valid (or freshly generated) activation key.
func (s *AccountService) ResendActivation(ctx fiber.Ctx, email string) (*model.User, error) {
	logger.Log.Debug("Resending activation for %s", email)

	var user model.User
	err := s.db.GORM().WithContext(ctx).Where("LOWER(email) = ?", strings.ToLower(email)).First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrUserNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("db error: %w", err)
	}

	if user.Activated {
		return nil, ErrUserAlreadyActivated
	}

	hasValidKey := user.ActivationKey != nil &&
		user.ActivationDate != nil &&
		time.Since(*user.ActivationDate) < ActivationTTL

	if hasValidKey {
		logger.Log.Debug("Reusing existing activation key for user %s", email)
	} else {
		newKey := generateRandomKey()
		now := time.Now()
		user.ActivationKey = &newKey
		user.ActivationDate = &now
		logger.Log.Debug("Generated new activation key for user %s", email)
	}

	if err := s.db.GORM().WithContext(ctx).
		Select("ActivationKey",
			"ActivationDate").Updates(&user).Error; err != nil {
		return nil, fmt.Errorf("failed to update user: %w", err)
	}
	return &user, nil
}

// RequestPasswordReset generates or reuses a reset key for an activated user.
func (s *AccountService) RequestPasswordReset(ctx fiber.Ctx, email string) (*model.User, error) {
	logger.Log.Debug("Password reset request for %s", email)

	var user model.User
	err := s.db.GORM().WithContext(ctx).
		Where("LOWER(email) = ? AND activated = ?", strings.ToLower(email), true).First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrUserNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("db error: %w", err)
	}

	hasValidKey := user.ResetKey != nil &&
		user.ResetDate != nil &&
		time.Since(*user.ResetDate) < ResetKeyTTL

	if hasValidKey {
		logger.Log.Debug("Reusing existing reset key for user %s", email)
	} else {
		newKey := generateRandomKey()
		now := time.Now()
		user.ResetKey = &newKey
		user.ResetDate = &now
		logger.Log.Debug("Generated new reset key for user %s", email)
	}

	if err := s.db.GORM().WithContext(ctx).
		Select("ResetKey",
			"ResetDate").Updates(&user).Error; err != nil {
		return nil, fmt.Errorf("failed to update user: %w", err)
	}
	return &user, nil
}

// CompletePasswordReset sets a new password if the reset key is still valid.
func (s *AccountService) CompletePasswordReset(ctx fiber.Ctx, key, newPassword string) (*model.User, error) {
	logger.Log.Debug("Completing password reset with key")

	var user model.User
	err := s.db.GORM().WithContext(ctx).
		Where("reset_key = ?", key).First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrUserNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("db error: %w", err)
	}

	if user.ResetDate == nil || time.Since(*user.ResetDate) > ResetKeyTTL {
		return nil, ErrUserNotFound
	}

	hashedPwd, err := hashPassword(newPassword)

	if err != nil {
		return nil, fmt.Errorf("failed to hash password: %w", err)
	}

	user.PasswordHash = hashedPwd
	user.ResetKey = nil
	user.ResetDate = nil

	if err := s.db.GORM().WithContext(ctx).
		Select("PasswordHash",
			"ResetKey",
			"ResetDate").Save(&user).Error; err != nil {
		return nil, fmt.Errorf("failed to update password: %w", err)
	}

	logger.Log.Debug("Password reset completed for user id=%d", user.ID)
	return &user, nil
}

// ContactSupport saves a support message to the database.
func (s *AccountService) ContactSupport(ctx fiber.Ctx, req *dto.ContactRequestDTO) error {
	logger.Log.Debug("Received contact support message from %s: %s", req.Email, req.Subject)

	cm := &model.ContactMessage{
		Name:    req.Name,
		Email:   req.Email,
		Subject: req.Subject,
		Message: req.Message,
		SentAt:  time.Now(),
		Status:  model.ContactNew,
	}

	if err := s.db.GORM().WithContext(ctx).Create(cm).Error; err != nil {
		return fmt.Errorf("failed to save contact message: %w", err)
	}

	return nil
}

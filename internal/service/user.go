package service

import (
	"fmt"
	"strings"
	"time"

	"auth.ngelmak.org/internal/dto"
	"auth.ngelmak.org/internal/infra/db"
	"auth.ngelmak.org/internal/infra/vault"
	"auth.ngelmak.org/internal/model"
	"auth.ngelmak.org/internal/security"
	"auth.ngelmak.org/pkg/logger"
	"github.com/gofiber/fiber/v3"
)

// UserService manages user profile updates, security changes, and lifecycle.
// It relies on the global DB connection and any custom security context provider.
type UserService struct {
	db     *db.Database
	vc     *vault.Client
	signer *security.Signer
}

// NewUserService initializes the user service.
func NewUserService(
	db *db.Database,
	vc *vault.Client,
	signer *security.Signer,
) *UserService {
	return &UserService{db, vc, signer}
}

// Profile retrieves the full User entity for the currently authenticated user.
func (s *UserService) Profile(ctx fiber.Ctx) (*model.User, error) {
	principal := security.FromContext(ctx)

	var user model.User
	if err := s.db.GORM().WithContext(ctx).Where("id = ?", principal.ID).First(&user).Error; err != nil {
		return nil, ErrUserNotFound
	}
	return &user, nil
}

// changePassword validates the old password and sets a new one.
func (s *UserService) ChangePassword(ctx fiber.Ctx, currentPassword, newPassword string) error {
	user, err := s.Profile(ctx)
	if err != nil {
		return err
	}

	// Check current password
	if !checkPassword(currentPassword, user.PasswordHash) {
		return ErrInvalidCurrentPass
	}

	// Hash and set new password
	hashedPwd, err := hashPassword(newPassword)
	if err != nil {
		return err
	}

	user.PasswordHash = hashedPwd
	if err := s.db.GORM().Save(user).Error; err != nil {
		return fmt.Errorf("failed to update password: %w", err)
	}

	logger.Log.Debug("Password changed for user id=%d", user.ID)
	return nil
}

// UpdateLogin changes the user's login identifier.
func (s *UserService) UpdateLogin(ctx fiber.Ctx, newLogin string) (*model.User, error) {
	principal := security.FromContext(ctx)

	normalizedLogin := strings.ToLower(newLogin)
	if !loginRegex.MatchString(normalizedLogin) {
		return nil, ErrInvalidLogin
	}

	// If login is unchanged, return current user
	if normalizedLogin == principal.Login {
		return s.Profile(ctx)
	}

	// Check if login is taken by someone else
	var count int64
	if err := s.db.GORM().WithContext(ctx).Model(&model.User{}).
		Where("LOWER(login) = ? AND id != ?", normalizedLogin, principal.ID).
		Count(&count).Error; err != nil {
		return nil, fmt.Errorf("db error: %w", err)
	}
	if count > 0 {
		return nil, ErrLoginAlreadyUsed
	}

	// Update the login
	user, err := s.Profile(ctx)
	if err != nil {
		return nil, err
	}

	user.Login = normalizedLogin
	if err := s.db.GORM().WithContext(ctx).
		Select("Login").Updates(user).Error; err != nil {
		return nil, fmt.Errorf("failed to update login: %w", err)
	}

	logger.Log.Debug("Login updated for user id=%d", user.ID)
	return user, nil
}

// updateEmail changes the user's email and triggers re-activation.
func (s *UserService) UpdateEmail(ctx fiber.Ctx, newEmail string) (*model.User, error) {
	principal := security.FromContext(ctx)

	normalizedEmail := strings.ToLower(newEmail)

	// If email is unchanged, return current user
	if normalizedEmail == principal.Email {
		return s.Profile(ctx)
	}

	// Check if email is taken by someone else
	var count int64
	if err := s.db.GORM().WithContext(ctx).
		Model(&model.User{}).
		Where("LOWER(email) = ? AND id != ?", normalizedEmail, principal.ID).
		Count(&count).Error; err != nil {
		return nil, fmt.Errorf("db error: %w", err)
	}
	if count > 0 {
		return nil, ErrEmailAlreadyUsed
	}

	// Update the email and reset activation status
	user, err := s.Profile(ctx)
	if err != nil {
		return nil, err
	}

	user.Email = normalizedEmail
	user.Activated = false

	now := time.Now()
	actKey := generateRandomKey()
	user.ActivationKey = &actKey
	user.ActivationDate = &now

	if err := s.db.GORM().WithContext(ctx).
		Select("Email",
			"Activated",
			"ActivationKey",
			"ActivationDate").Updates(user).Error; err != nil {
		return nil, fmt.Errorf("failed to update email: %w", err)
	}

	logger.Log.Debug("Email updated for user id=%d", user.ID)
	return user, nil
}

// updateUser updates profile details (name, language, theme) for the current user.
func (s *UserService) UpdateUser(ctx fiber.Ctx, dto dto.UserUpdateDTO) (*model.User, error) {
	user, err := s.Profile(ctx)
	if err != nil {
		return nil, err
	}

	selected := make([]string, 0, 5)
	if dto.FirstName != nil {
		user.FirstName = *dto.FirstName
		selected = append(selected, "FirstName")
	}
	if dto.LastName != nil {
		user.LastName = *dto.LastName
		selected = append(selected, "LastName")
	}
	if dto.LangKey != nil {
		user.LangKey = *dto.LangKey
		selected = append(selected, "LangKey")
	}
	if dto.DarkModeEnabled != nil {
		user.DarkModeEnabled = *dto.DarkModeEnabled
		selected = append(selected, "DarkModeEnabled")
	}
	if dto.Timezone != nil {
		user.Timezone = *dto.Timezone
		selected = append(selected, "Timezone")
	}

	if err := s.db.GORM().WithContext(ctx).
		Select(selected).Updates(user).Error; err != nil {
		return nil, fmt.Errorf("failed to update user details: %w", err)
	}

	return user, nil
}

// requestAuthority creates a request for a new permission level.
// It assumes AuthoritiesConstants is a map or slice of valid authority strings.
func (s *UserService) RequestAuthority(
	ctx fiber.Ctx, req *dto.AccessApprovalDTO,
) (*model.AuthorityRequest, error) {
	user, err := s.Profile(ctx)
	if err != nil {
		return nil, err
	}

	// Check if the authority exists in the system
	reqAuth, err := security.ParseAuthority(req.AuthorityName)
	if err != nil {
		return nil, err
	}

	auth := &model.AuthorityRequest{
		UserID:     user.ID,
		Motivation: req.Motivation,
		Authority:  model.Authority{Name: reqAuth.String()},
		Status:     model.ReqPending, // Default status
	}

	if err := s.db.GORM().WithContext(ctx).Create(auth).Error; err != nil {
		return nil, fmt.Errorf("failed to save authority request: %w", err)
	}

	logger.Log.Debug("Authority request created for user id=%d", user.ID)
	return auth, nil
}

// GetCurrentUserAuthorityRequests returns all pending/completed authority requests for the current user.
func (s *UserService) GetCurrentUserAuthorityRequests(ctx fiber.Ctx) ([]*model.AuthorityRequest, error) {
	user, err := s.Profile(ctx)
	if err != nil {
		return nil, err
	}

	var requests []*model.AuthorityRequest
	if err = s.db.GORM().WithContext(ctx).
		Where("user_id = ?", user.ID).Order("created_at DESC").Find(&requests).Error; err != nil {
		return nil, fmt.Errorf("failed to fetch requests: %w", err)
	}

	return requests, nil
}

// RequestForCertification marks the user's certification as pending and stores the encrypted document ID.
func (s *UserService) RequestForCertification(ctx fiber.Ctx, dto dto.CertificationDTO) error {
	user, err := s.Profile(ctx)
	if err != nil {
		return err
	}

	// TODO: load the key from HashiCorp Vault or config, never from source code.
	const certDocKeyName = "certification-docs"

	encrypted, err := s.vc.Encrypt(ctx, certDocKeyName, []byte(dto.DocIdentification))
	if err != nil {
		return fmt.Errorf("failed to encrypt document identification: %w", err)
	}

	user.DocType = &dto.DocType
	user.DocIDHash = &encrypted
	user.CertificationStatus = model.CertPending

	if err := s.db.GORM().WithContext(ctx).
		Select("DocType", "DocIDHash", "CertificationStatus").
		Updates(user).Error; err != nil {
		return fmt.Errorf("failed to update certification: %w", err)
	}

	logger.Log.Debug("Certification requested for user id=%d", user.ID)
	return nil
}

// DeleteUser marks the current user for deletion.
func (s *UserService) DeleteUser(ctx fiber.Ctx) error {
	principal := security.FromContext(ctx)

	if err := s.db.GORM().WithContext(ctx).Delete(&model.User{}, principal.ID).Error; err != nil {
		return fmt.Errorf("failed to mark for deletion: %w", err)
	}

	logger.Log.Debug("User id=%d marked for deletion", principal.ID)
	return nil
}

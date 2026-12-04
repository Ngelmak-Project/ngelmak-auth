package service

import (
	"encoding/json"
	"fmt"
	"log"
	"strconv"
	"time"

	"auth.ngelmak.org/internal/dto"
	"auth.ngelmak.org/internal/model"
	"auth.ngelmak.org/internal/security"
	"auth.ngelmak.org/internal/service/audit"
	"auth.ngelmak.org/pkg/logger"
	"github.com/gofiber/fiber/v3"
	"gorm.io/gorm"
)

type AdminService struct {
	*UserService
}

func NewAdminService(
	userService *UserService,
) *AdminService {
	return &AdminService{userService}
}

func (s *AdminService) GetUser(ctx fiber.Ctx, id uint64) (*model.User, error) {

	var user model.User
	if err := s.db.GORM().WithContext(ctx).
		Where("id = ?", id).
		First(&user).Error; err != nil {
		return nil, fmt.Errorf("Error fetching user: %w", err)
	}

	return &user, nil
}

func (s *AdminService) GetUsers(ctx fiber.Ctx, q string, pagination *dto.Pagination) ([]*model.User, error) {
	var users []*model.User
	if err := s.db.GORM().WithContext(ctx).
		Order("created_at DESC").
		Limit(pagination.PageSize).
		Offset((pagination.Page - 1) * pagination.PageSize).
		Find(&users).Error; err != nil {
		return nil, fmt.Errorf("Error fetching user: %w", err)
	}

	return users, nil
}

// setActive toggles the activation status of a user.
func (s *AdminService) SetActive(ctx fiber.Ctx, req *dto.ActiveUserDTO) (*model.User, error) {
	logger.Log.Debug("Setting user active status to %v for user id %d", req.Active, req.ID)

	var user model.User
	err := s.db.GORM().WithContext(ctx).
		Where("id = ?", req.ID).First(&user).Error
	if err != nil {
		return nil, ErrUserNotFound
	}

	user.Activated = req.Active
	user.ActivationKey = nil // Clear activation key when manually activating

	if err := s.db.GORM().WithContext(ctx).
		Select("Activated", "ActivationKey").
		Updates(&user).Error; err != nil {
		return nil, fmt.Errorf("failed to update active status: %w", err)
	}

	logger.Log.Debug("Activated user: %d", user.ID)
	return &user, nil
}

// SetBlockedStatus blocks or unblocks a user and records the change.
func (s *AdminService) SetBlockedStatus(
	ctx fiber.Ctx,
	req *dto.BlockUserDTO,
	status bool,
) (*model.User, error) {
	logger.Log.Debug("Setting user block status to %v for user id %d", status, req.ID)

	adminUser := security.FromContext(ctx)

	var user model.User
	if err := s.db.GORM().WithContext(ctx).Where("id = ?", req.ID).First(&user).Error; err != nil {
		return nil, ErrUserNotFound
	}

	wasBlocked := user.Blocked
	user.Blocked = status

	action := model.Unblocked
	if status {
		action = model.Blocked
	}

	// Skip the write and audit row when nothing changes.
	if wasBlocked == status {
		return &user, nil
	}

	beforeJSON, err := json.Marshal(map[string]bool{"blocked": wasBlocked})
	if err != nil {
		return nil, fmt.Errorf("marshal block snapshot: %w", err)
	}
	afterJSON, err := json.Marshal(map[string]bool{"blocked": status})
	if err != nil {
		return nil, fmt.Errorf("marshal block snapshot: %w", err)
	}
	before, after := string(beforeJSON), string(afterJSON)

	err = s.db.GORM().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Select("Blocked").Updates(&user).Error; err != nil {
			return fmt.Errorf("failed to update block status: %w", err)
		}

		return audit.RecordAudit(tx, model.AuditEntry{
			AdminID:      adminUser.ID,
			EntityType:   model.EntityUser,
			EntityKey:    strconv.FormatUint(user.ID, 10),
			TargetUserID: &user.ID,
			Action:       action,
			Reason:       req.Reason,
			Before:       &before,
			After:        &after,
		})
	})
	if err != nil {
		return nil, err
	}

	logger.Log.Debug("Blocked user: %d", user.ID)
	return &user, nil
}

// Certificate approves a user's certification and records the change.
func (s *AdminService) Certificate(
	ctx fiber.Ctx,
	req *dto.CertificationDTO,
) (*model.User, error) {
	logger.Log.Debug("Certification for user id %d", req.ID)

	adminUser := security.FromContext(ctx)

	var user model.User
	if err := s.db.GORM().WithContext(ctx).Where("id = ?", req.ID).First(&user).Error; err != nil {
		return nil, ErrUserNotFound
	}

	before, err := certSnapshotJSON(&user)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	user.CertifiedDate = &now
	user.CertificationStatus = model.CertApproved

	after, err := certSnapshotJSON(&user)
	if err != nil {
		return nil, err
	}

	err = s.db.GORM().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Select("CertifiedDate", "CertificationStatus").
			Updates(&user).Error; err != nil {
			return fmt.Errorf("failed to certify user: %w", err)
		}

		return audit.RecordAudit(tx, model.AuditEntry{
			AdminID:      adminUser.ID,
			EntityType:   model.EntityUser,
			EntityKey:    strconv.FormatUint(user.ID, 10),
			TargetUserID: &user.ID,
			Reason:       req.Reason,
			Action:       model.Approved,
			Before:       before,
			After:        after,
		})
	})
	if err != nil {
		return nil, err
	}

	return &user, nil
}

// CertificationWithdrawal rejects a user's certification and records the change.
func (s *AdminService) CertificationWithdrawal(
	ctx fiber.Ctx,
	req *dto.CertificationWithdrawalDTO,
) (*model.User, error) {
	logger.Log.Debug("Certification for user id %d", req.ID)

	adminUser := security.FromContext(ctx)

	var user model.User
	if err := s.db.GORM().WithContext(ctx).Where("id = ?", req.ID).First(&user).Error; err != nil {
		return nil, ErrUserNotFound
	}

	before, err := certSnapshotJSON(&user)
	if err != nil {
		return nil, err
	}

	user.CertificationStatus = model.CertRejected
	user.DocType = nil
	user.DocIDHash = nil
	user.CertifiedDate = nil

	after, err := certSnapshotJSON(&user)
	if err != nil {
		return nil, err
	}

	err = s.db.GORM().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Select(
			"CertificationStatus",
			"DocType",
			"DocIDHash",
			"CertifiedDate",
		).Updates(&user).Error; err != nil {
			return fmt.Errorf("failed to withdraw certification: %w", err)
		}

		return audit.RecordAudit(tx, model.AuditEntry{
			AdminID:      adminUser.ID,
			EntityType:   model.EntityUser,
			EntityKey:    strconv.FormatUint(user.ID, 10),
			TargetUserID: &user.ID,
			Action:       model.Rejected,
			Reason:       req.Reason,
			Before:       before,
			After:        after,
		})
	})
	if err != nil {
		return nil, err
	}

	return &user, nil
}

// certSnapshot captures only the certification state for the audit trail.
// Document identifiers are deliberately excluded.
type certSnapshot struct {
	CertificationStatus model.CertificationStatus `json:"certificationStatus"`
	CertifiedDate       *time.Time                `json:"certifiedDate"`
}

func certSnapshotJSON(u *model.User) (*string, error) {
	b, err := json.Marshal(certSnapshot{
		CertificationStatus: u.CertificationStatus,
		CertifiedDate:       u.CertifiedDate,
	})
	if err != nil {
		return nil, fmt.Errorf("marshal certification snapshot: %w", err)
	}
	s := string(b)
	return &s, nil
}

// GrantAuthorities grants one or more authorities to a user.
func (s *AdminService) GrantAuthorities(
	ctx fiber.Ctx,
	req *dto.GrantAuthorityDTO,
) (*model.User, error) {
	var user model.User
	err := s.db.GORM().WithContext(ctx).Where("id = ?", req.ID).First(&user).Error
	if err != nil {
		return nil, ErrUserNotFound
	}

	// Fetch authorities from DB to get the Authority entities
	var authorities []*model.Authority
	err = s.db.GORM().WithContext(ctx).Where("name IN ?", req.AuthorityNames).Find(&authorities).Error
	if err != nil {
		return nil, fmt.Errorf("failed to fetch authorities: %w", err)
	}

	return s.grantAuthoritiesToUser(ctx, &user, authorities, req.Reason)
}

// GrantAuthorities adds the named authorities to a user and records an audit entry for each.
func (s *AdminService) grantAuthoritiesToUser(
	ctx fiber.Ctx,
	targetUser *model.User,
	authorities []*model.Authority,
	reason string,
) (*model.User, error) {
	adminUser := security.FromContext(ctx)

	// Add authorities to user
	if err := s.db.GORM().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Link authorities to the user through the join table
		if err := tx.Model(targetUser).Association("Authorities").Append(authorities); err != nil {
			return fmt.Errorf("failed to associate authorities: %w", err)
		}

		// Record one history row per authority granted
		for _, a := range authorities {
			key := fmt.Sprintf("%d:%s", targetUser.ID, a.Name)
			if err := audit.RecordAudit(tx, model.AuditEntry{
				AdminID:      adminUser.ID,
				EntityType:   model.EntityUserAuthority,
				EntityKey:    key,
				TargetUserID: &targetUser.ID,
				Action:       model.Approved,
				Reason:       reason,
			}); err != nil {
				return err
			}
		}

		return nil
	}); err != nil {
		return nil, err
	}

	logger.Log.Debug("Granted authorities to user %d", targetUser.ID)
	return targetUser, nil
}

// RevokeAuthorities revokes one or more authorities from a user.
func (s *AdminService) RevokeAuthorities(
	ctx fiber.Ctx,
	req *dto.GrantAuthorityDTO,
) (*model.User, error) {
	var user model.User
	err := s.db.GORM().WithContext(ctx).Where("id = ?", req.ID).First(&user).Error
	if err != nil {
		return nil, ErrUserNotFound
	}

	// Fetch the specific authorities the user currently has
	var currentAuths []*model.Authority
	err = s.db.GORM().WithContext(ctx).Model(&user).Association("Authorities").Find(&currentAuths)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch user authorities: %w", err)
	}

	var toRevoke []*model.Authority
	for _, a := range currentAuths {
		for _, name := range req.AuthorityNames {
			if a.Name == name {
				toRevoke = append(toRevoke, a)
			}
		}
	}

	return s.revokeAuthoritiesFromUser(ctx, &user, toRevoke, req.Reason)
}

// revokeAuthoritiesFromUser revokes authorities from a target user entity.
func (s *AdminService) revokeAuthoritiesFromUser(
	ctx fiber.Ctx,
	targetUser *model.User,
	authorities []*model.Authority,
	reason string,
) (*model.User, error) {
	adminUser := security.FromContext(ctx)

	// Remove authorities
	if err := s.db.GORM().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(targetUser).Association("Authorities").Delete(authorities); err != nil {
			return fmt.Errorf("failed to remove authorities: %w", err)
		}

		// Record one history row per authority revoked
		for _, a := range authorities {
			key := fmt.Sprintf("%d:%s", targetUser.ID, a.Name)
			if err := audit.RecordAudit(tx, model.AuditEntry{
				AdminID:      adminUser.ID,
				EntityType:   model.EntityUserAuthority,
				EntityKey:    key,
				TargetUserID: &targetUser.ID,
				Action:       model.Revoked,
				Reason:       reason,
			}); err != nil {
				return err
			}
		}

		return nil
	}); err != nil {
		return nil, err
	}

	logger.Log.Debug("Revoked authorities from user %d", targetUser.ID)
	return targetUser, nil
}

// HandleAuthorityRequest approves or rejects a pending authority request.
func (s *AdminService) HandleAuthorityRequest(
	ctx fiber.Ctx,
	req *dto.AuthorityRequestDecisionDTO,
) (*model.User, error) {
	var request model.AuthorityRequest
	err := s.db.GORM().WithContext(ctx).Where("id = ?", req.ID).First(&request).Error
	if err != nil {
		return nil, ErrAuthorityRequestNotFound
	}

	if req.Approve {
		return s.grantAuthoritiesToUser(ctx, request.User, []*model.Authority{&request.Authority}, req.Reason)
	} else {
		return s.revokeAuthoritiesFromUser(ctx, request.User, []*model.Authority{&request.Authority}, req.Reason)
	}
}

// FindAllContactMessages retrieves paginated contact messages.
// pageable is simplified to Page and Size for Go.
func (s *AdminService) FindAllContactMessages(
	ctx fiber.Ctx,
	pagination *dto.Pagination,
) ([]*model.ContactMessage, error) {
	logger.Log.Debug("Request to get all ContactMessages")

	var messages []*model.ContactMessage
	var total int64

	// Count
	if err := s.db.GORM().WithContext(ctx).Model(&model.ContactMessage{}).Count(&total).Error; err != nil {
		return nil, fmt.Errorf("failed to count messages: %w", err)
	}

	// Paginate
	offset := (pagination.Page - 1) * pagination.PageSize
	if err := s.db.GORM().WithContext(ctx).
		Order("sent_at DESC").
		Offset(offset).
		Limit(pagination.PageSize).
		Find(&messages).Error; err != nil {
		return nil, fmt.Errorf("failed to fetch messages: %w", err)
	}

	return messages, nil
}

// FindAllUntreatedContactMessages retrieves paginated contact messages with status NEW.
func (s *AdminService) FindAllUntreatedContactMessages(ctx fiber.Ctx, page, size int) (*dto.PageDTO[model.ContactMessage], error) {
	logger.Log.Debug("Request to get all Untreated ContactMessages")

	var messages []*model.ContactMessage
	var total int64

	// Count
	if err := s.db.GORM().WithContext(ctx).Model(&model.ContactMessage{}).Where("status = ?", model.ContactNew).Count(&total).Error; err != nil {
		return nil, fmt.Errorf("failed to count untreated messages: %w", err)
	}

	// Paginate
	offset := (page - 1) * size
	if err := s.db.GORM().WithContext(ctx).Where("status = ?", model.ContactNew).Order("sent_at DESC").Offset(offset).Limit(size).Find(&messages).Error; err != nil {
		return nil, fmt.Errorf("failed to fetch untreated messages: %w", err)
	}

	return &dto.PageDTO[model.ContactMessage]{
		Content: messages,
		Total:   total,
		Page:    page,
		Size:    size,
	}, nil
}

// CloseContactMessage marks a contact message as CLOSED.
func (s *AdminService) CloseContactMessage(ctx fiber.Ctx, id uint64) (*model.ContactMessage, error) {
	logger.Log.Debug("Closing ContactMessage id %d", id)

	var message model.ContactMessage
	err := s.db.GORM().WithContext(ctx).Where("id = ?", id).First(&message).Error
	if err != nil {
		return nil, ErrContactMessageNotFound
	}

	message.Status = model.ContactClosed

	if err := s.db.GORM().Save(&message).Error; err != nil {
		return nil, fmt.Errorf("failed to close message: %w", err)
	}

	return &message, nil
}

// RemoveNotActivatedUsers is a scheduled task to delete users inactive for > 30 days.
func (s *AdminService) RemoveNotActivatedUsers(ctx fiber.Ctx) error {
	cutoff := time.Now().AddDate(0, 0, -30)

	// Find IDs of unactivated users created before cutoff
	var ids []uint64
	err := s.db.GORM().WithContext(ctx).Model(&model.User{}).Where("activated = ? AND created_at < ?", false, cutoff).Pluck("id", &ids).Error
	if err != nil {
		return fmt.Errorf("failed to find inactive users: %w", err)
	}

	if len(ids) == 0 {
		logger.Log.Debug("No inactive users to delete.")
		return nil
	}

	// Delete the users
	result := s.db.GORM().WithContext(ctx).Where("id IN ?", ids).Delete(&model.User{})
	if result.Error != nil {
		return fmt.Errorf("failed to delete users: %w", result.Error)
	}

	logger.Log.Debug("Permanently deleted %d inactive users", result.RowsAffected)
	return nil
}

// removeDeletedUsers is a scheduled task to permanently delete users marked for deletion > 30 days ago.
// In Go, this is usually handled by a cron library (e.g., robfig/cron) calling this method.
func (s *UserService) removeDeletedUsers() error {
	cutoff := time.Now().AddDate(0, 0, -30) // 30 days ago

	// Find IDs of users marked for deletion before the cutoff
	var ids []uint
	err := s.db.GORM().Model(&model.User{}).Where("deleted_at < ?", cutoff).Pluck("id", &ids).Error
	if err != nil {
		return fmt.Errorf("failed to find deleted users: %w", err)
	}

	if len(ids) == 0 {
		log.Println("[INFO] No users to delete at this time.")
		return nil
	}

	// Delete the users
	result := s.db.GORM().Where("id IN ?", ids).Delete(&model.User{})
	if result.Error != nil {
		return fmt.Errorf("failed to delete users: %w", result.Error)
	}

	logger.Log.Debug("Permanently deleted %d users", result.RowsAffected)
	return nil
}

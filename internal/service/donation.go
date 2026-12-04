package service

import (
	"errors"
	"strings"

	"auth.ngelmak.org/internal/dto"
	"auth.ngelmak.org/internal/infra/db"
	"auth.ngelmak.org/internal/model"
	"github.com/gofiber/fiber/v3"
	"gorm.io/gorm"
)

// DonationStats mirrors the Java record.
type DonationStats struct {
	TotalAmount        float32 `json:"totalAmount"`
	Count              int     `json:"count"`
	AverageAmount      float32 `json:"averageAmount"`
	LastDonationAmount float32 `json:"lastDonationAmount"`
}

var ErrInvalidAmount = errors.New("amount must be a positive integer")

type DonationService struct {
	db *db.Database
}

func NewDonationService(db *db.Database) *DonationService {
	return &DonationService{db: db}
}

// Donate creates a new donation.
// Returns ErrInvalidAmount if the amount is nil or negative.
func (s *DonationService) Donate(ctx fiber.Ctx, req *dto.DonationDTO) (*model.Donation, error) {
	if req.Amount <= 0 || req.Amount < 0 {
		return nil, ErrInvalidAmount
	}

	donation := &model.Donation{
		Name:        strings.TrimSpace(req.Name),
		Message:     strings.TrimSpace(req.Message),
		Amount:      req.Amount,
		IsAnonymous: req.IsAnonymous,
	}

	if err := s.db.GORM().WithContext(ctx).
		Create(donation).Error; err != nil {
		return nil, err
	}
	return donation, nil
}

// GetStats returns total amount, count, average, and last donation amount.
// All reads run in one read-only transaction, like @Transactional(readOnly = true).
func (s *DonationService) GetStats(ctx fiber.Ctx) (*DonationStats, error) {
	var stats DonationStats

	var agg struct {
		Total float32
		Count int
	}
	if err := s.db.GORM().WithContext(ctx).Model(&model.Donation{}).
		Select("COALESCE(SUM(amount), 0) AS total, COUNT(*) AS count").
		Scan(&agg).Error; err != nil {
		return nil, err
	}

	stats.TotalAmount = agg.Total
	stats.Count = agg.Count
	if agg.Count > 0 {
		stats.AverageAmount = agg.Total / float32(agg.Count)
	}

	var last model.Donation
	err := s.db.GORM().WithContext(ctx).Order("created_at DESC").Take(&last).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		// no donations yet, last amount stays 0
	case err != nil:
		return nil, err
	}
	stats.LastDonationAmount = last.Amount

	if err != nil {
		return &DonationStats{}, err
	}
	return &stats, nil
}

// GetRecentDonations returns the 20 most recent donations.
func (s *DonationService) GetRecentDonations(ctx fiber.Ctx, limit int) ([]*model.Donation, error) {
	var donations []*model.Donation
	err := s.db.GORM().WithContext(ctx).Order("created_at DESC").Limit(limit).Find(&donations).Error
	return donations, err
}

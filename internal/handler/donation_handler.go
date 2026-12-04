package handler

import (
	"net/http"
	"strconv"

	"auth.ngelmak.org/internal/dto"
	"auth.ngelmak.org/internal/middleware"
	"auth.ngelmak.org/internal/security"
	"auth.ngelmak.org/internal/service"

	"github.com/gofiber/fiber/v3"
)

type DonationHandler struct {
	donationService *service.DonationService
	singer          *security.Signer
}

func NewDonationHandler(
	ds *service.DonationService,
	singer *security.Signer,
) *DonationHandler {
	return &DonationHandler{ds, singer}
}

func (h *DonationHandler) RegisterRoutes(engine *fiber.App) {
	api := engine.Group("/api/v1/api")

	api.Post("/donation", h.Donate)
	api.Get("/public/donation/stats", h.GetStats, middleware.HasAnyAuthority(h.singer, security.Admin))
	api.Get("/public/donation/recent", h.GetRecent, h.GetStats, middleware.HasAnyAuthority(h.singer, security.Admin))
}

// POST /api/v1/donation (admin only)
func (h *DonationHandler) Donate(c fiber.Ctx) error {
	var req dto.DonationDTO
	if err := c.Bind().Body(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid request body")
	}

	donation, err := h.donationService.Donate(c, &req)
	if err != nil {
		return err
	}
	return c.Status(http.StatusCreated).JSON(donation)
}

// GET /api/v1/public/donation/stats
func (h *DonationHandler) GetStats(c fiber.Ctx) error {
	stats, err := h.donationService.GetStats(c)
	if err != nil {
		return err
	}
	return c.JSON(stats)
}

// GET /api/v1/public/donation/recent?limit=20
func (h *DonationHandler) GetRecent(c fiber.Ctx) error {
	limit, err := parsePositiveInt(c.Query("limit", "20"))
	if err != nil {
		return err
	}

	donations, err := h.donationService.GetRecentDonations(c, limit)
	if err != nil {
		return err
	}
	return c.JSON(donations)
}

// parsePositiveInt parses a positive integer or returns 400.
func parsePositiveInt(raw string) (int, error) {
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return 0, fiber.NewError(fiber.StatusBadRequest, "limit must be a positive integer")
	}
	return n, nil
}

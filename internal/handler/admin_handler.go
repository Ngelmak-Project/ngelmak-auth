package handler

import (
	"strconv"
	"strings"

	"auth.ngelmak.org/internal/dto"
	"auth.ngelmak.org/internal/middleware"
	"auth.ngelmak.org/internal/security"
	"auth.ngelmak.org/internal/service"
	"auth.ngelmak.org/internal/service/email"

	"github.com/gofiber/fiber/v3"
)

type AdminHandler struct {
	adminService *service.AdminService
	mailService  *email.Mailer
	singer       *security.Signer
}

func NewAdminHandler(
	as *service.AdminService,
	ms *email.Mailer,
	singer *security.Signer,
) *AdminHandler {
	return &AdminHandler{as, ms, singer}
}

func (h *AdminHandler) RegisterRoutes(engine *fiber.App) {
	admin := engine.Group("/api/v1/admin", middleware.HasAnyAuthority(h.singer, security.Admin))

	admin.Get("/users", h.GetAllUsers)
	admin.Get("/users/:id", h.GetUser)
	admin.Put("/users/active", h.SetActive)
	admin.Put("/users/authorities/grant", h.GrantAuthorities)
	admin.Put("/users/authorities/revoke", h.RevokeAuthorities)
	admin.Put("/users/authorities/requests", h.HandleAuthorityRequest)
	admin.Put("/users/block", h.BlockUser)
	admin.Put("/users/unblock/:id", h.UnblockUser)
	admin.Put("/users/certification", h.CertifyUser)
	admin.Put("/users/certification/withdrawal/:id", h.WithdrawCertification)
	admin.Get("/contacts", h.GetContactMessages)
	admin.Put("/contacts/close/:id", h.CloseContactMessage)
}

// parseID reads a required int64 from a route param or query key.
func parseID(c fiber.Ctx, key string) (uint64, error) {
	raw := c.Params(key)
	if raw == "" {
		raw = c.Query(key)
	}

	id, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, fiber.NewError(fiber.StatusBadRequest, "invalid "+key)
	}
	return id, nil
}

// GET /api/v1/admin/users?page=1&pageSize=20&q=
func (h *AdminHandler) GetAllUsers(c fiber.Ctx) error {
	pagination := dto.Pagination{Page: 1, PageSize: 20}
	// Binds ?page=&pageSize=&q= from the query string.
	if err := c.Bind().Query(&pagination); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid query parameters")
	}
	q := strings.TrimSpace(c.Query("q"))

	users, err := h.adminService.GetUsers(c, q, &pagination)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{
		"data":     users,
		"page":     pagination.Page,
		"pageSize": pagination.PageSize,
	})
}

// GET /api/v1/admin/users/:id
func (h *AdminHandler) GetUser(c fiber.Ctx) error {
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}

	user, err := h.adminService.GetUser(c, id)
	if err != nil {
		return err
	}
	return c.JSON(user)
}

// PUT /api/v1/admin/users/active
func (h *AdminHandler) SetActive(c fiber.Ctx) error {
	var req dto.ActiveUserDTO
	if err := c.Bind().Body(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid request body")
	}

	user, err := h.adminService.SetActive(c, &req)
	if err != nil {
		return err
	}
	return c.JSON(user)
}

// PUT /api/v1/admin/users/authorities/grant
func (h *AdminHandler) GrantAuthorities(c fiber.Ctx) error {
	var req dto.GrantAuthorityDTO
	if err := c.Bind().Body(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid request body")
	}

	user, err := h.adminService.GrantAuthorities(c, &req)
	if err != nil {
		return err
	}

	// Notify newly-moderated users; never fail the request over email.
	if containsFold(req.AuthorityNames, "MODERATOR") {
		// h.mailService.SendModeratorAcceptance(c.Context(), user) //nolint:errcheck
	}
	return c.JSON(user)
}

// PUT /api/v1/admin/users/authorities/revoke
func (h *AdminHandler) RevokeAuthorities(c fiber.Ctx) error {
	var req dto.GrantAuthorityDTO
	if err := c.Bind().Body(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid request body")
	}

	user, err := h.adminService.RevokeAuthorities(c, &req)
	if err != nil {
		return err
	}
	return c.JSON(user)
}

// PUT /api/v1/admin/users/authorities/requests
func (h *AdminHandler) HandleAuthorityRequest(c fiber.Ctx) error {
	var req dto.AuthorityRequestDecisionDTO
	if err := c.Bind().Body(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid request body")
	}
	if req.ID <= 0 {
		return fiber.NewError(fiber.StatusBadRequest, "id is required")
	}

	user, err := h.adminService.HandleAuthorityRequest(c, &req)
	if err != nil {
		return err
	}
	return c.JSON(user)
}

// PUT /api/v1/admin/users/block
func (h *AdminHandler) BlockUser(c fiber.Ctx) error {
	var req dto.BlockUserDTO
	if err := c.Bind().Body(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid request body")
	}

	user, err := h.adminService.SetBlockedStatus(c, &req, true)

	if err != nil {
		return err
	}

	// h.mailService.SendSuspensionNotice(c.Context(), &user, &req.Duration, req.Reason, req.ContentType, req.AppealID) //nolint:errcheck
	return c.JSON(user)
}

// PUT /api/v1/admin/users/unblock
func (h *AdminHandler) UnblockUser(c fiber.Ctx) error {
	var req dto.BlockUserDTO
	if err := c.Bind().Body(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid request body")
	}

	user, err := h.adminService.SetBlockedStatus(c, &req, false)
	if err != nil {
		return err
	}
	return c.JSON(user)
}

// PUT /api/v1/admin/users/certification
func (h *AdminHandler) CertifyUser(c fiber.Ctx) error {
	var req dto.CertificationDTO
	if err := c.Bind().Body(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid request body")
	}

	user, err := h.adminService.Certificate(c, &req)
	if err != nil {
		return err
	}
	return c.JSON(user)
}

// PUT /api/v1/admin/users/certification/withdrawal/:id
func (h *AdminHandler) WithdrawCertification(c fiber.Ctx) error {
	var req dto.CertificationWithdrawalDTO
	if err := c.Bind().Body(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid request body")
	}

	user, err := h.adminService.CertificationWithdrawal(c, &req)
	if err != nil {
		return err
	}
	return c.JSON(user)
}

// GET /api/v1/admin/contacts?page=0&pageSize=20
func (h *AdminHandler) GetContactMessages(c fiber.Ctx) error {
	var pagination dto.Pagination
	if err := c.Bind().Query(&pagination); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid query parameters")
	}

	messages, err := h.adminService.FindAllContactMessages(c, &pagination)
	if err != nil {
		return err
	}

	return c.JSON(fiber.Map{
		"data":     messages,
		"page":     pagination.Page,
		"pageSize": pagination.PageSize,
	})
}

// PUT /api/v1/admin/contacts/close/:id
func (h *AdminHandler) CloseContactMessage(c fiber.Ctx) error {
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}

	msg, err := h.adminService.CloseContactMessage(c, id)
	if err != nil {
		return err
	}
	return c.JSON(msg)
}

func containsFold(haystack []string, needle string) bool {
	for _, s := range haystack {
		if strings.EqualFold(strings.TrimSpace(s), needle) {
			return true
		}
	}
	return false
}

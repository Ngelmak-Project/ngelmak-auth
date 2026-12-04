package handler

import (
	"net/http"
	"strings"

	"auth.ngelmak.org/internal/dto"
	"auth.ngelmak.org/internal/middleware"
	"auth.ngelmak.org/internal/security"
	"auth.ngelmak.org/internal/service"
	"auth.ngelmak.org/internal/service/email"

	"github.com/gofiber/fiber/v3"
)

type UserHandler struct {
	userService *service.UserService
	mailService *email.Mailer
	singer      *security.Signer
}

func NewUserHandler(
	as *service.UserService,
	ms *email.Mailer,
	singer *security.Signer,
) *UserHandler {
	return &UserHandler{as, ms, singer}
}

func (h *UserHandler) RegisterRoutes(engine *fiber.App) {
	me := engine.Group("/api/v1/me", middleware.HasAnyAuthority(h.singer, security.User))

	me.Get("/", h.GetMe)
	me.Put("/", h.UpdateMe)
	me.Delete("/", h.DeleteMe)
	me.Post("/password", h.ChangePassword)
	me.Put("/email", h.UpdateEmail)
	me.Put("/login", h.UpdateLogin)
	me.Post("/authorities", h.RequestAuthority)
	me.Get("/authorities", h.GetAuthorityRequests)
}

// GET /api/v1/me
func (h *UserHandler) GetMe(c fiber.Ctx) error {
	user, err := h.userService.Profile(c)
	if err != nil {
		return err
	}
	return c.JSON(user)
}

// PUT /api/v1/me
func (h *UserHandler) UpdateMe(c fiber.Ctx) error {
	var req dto.UserUpdateDTO
	if err := c.Bind().Body(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid request body")
	}

	user, err := h.userService.UpdateUser(c, req)
	if err != nil {
		return err
	}
	return c.JSON(user)
}

// DELETE /api/v1/me
func (h *UserHandler) DeleteMe(c fiber.Ctx) error {
	if err := h.userService.DeleteUser(c); err != nil {
		return err
	}
	return c.SendStatus(http.StatusNoContent)
}

// POST /api/v1/me/password
func (h *UserHandler) ChangePassword(c fiber.Ctx) error {
	var req dto.PasswordChangeDTO
	if err := c.Bind().Body(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid request body")
	}

	if err := h.userService.ChangePassword(c, req.CurrentPassword, req.NewPassword); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"message": "Password changed"})
}

// PUT /api/v1/me/email
func (h *UserHandler) UpdateEmail(c fiber.Ctx) error {
	var req dto.EmailUpdateDTO
	if err := c.Bind().Body(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid request body")
	}

	user, err := h.userService.UpdateEmail(c, strings.TrimSpace(req.Email))
	if err != nil {
		return err
	}

	// h.mailService.SendEmailVerificationEmail(c, user) //nolint:errcheck

	return c.JSON(user)
}

// PUT /api/v1/me/login
func (h *UserHandler) UpdateLogin(c fiber.Ctx) error {
	var req dto.LoginUpdateDTO
	if err := c.Bind().Body(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid request body")
	}

	user, err := h.userService.UpdateEmail(c, strings.TrimSpace(req.Login))
	if err != nil {
		return err
	}
	return c.JSON(user)
}

// POST /api/v1/me/authorities
func (h *UserHandler) RequestAuthority(c fiber.Ctx) error {
	var req dto.AccessApprovalDTO
	if err := c.Bind().Body(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid request body")
	}

	if _, err := h.userService.RequestAuthority(c, &req); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"message": "Authority request submitted"})
}

// GET /api/v1/me/authorities
func (h *UserHandler) GetAuthorityRequests(c fiber.Ctx) error {
	reqs, err := h.userService.GetCurrentUserAuthorityRequests(c)
	if err != nil {
		return err
	}
	return c.JSON(reqs)
}

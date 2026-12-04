package handler

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"auth.ngelmak.org/internal/dto"
	"auth.ngelmak.org/internal/service"
	"auth.ngelmak.org/internal/service/email"
	"auth.ngelmak.org/pkg/logger"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/limiter"
)

const refreshTokenCookie = "refreshToken"

type AccoutHandler struct {
	authService *service.AccountService
	mailer      *email.Mailer
}

func NewAccoutHandler(
	auth *service.AccountService,
	mail *email.Mailer,
) *AccoutHandler {
	return &AccoutHandler{authService: auth, mailer: mail}
}

func (h *AccoutHandler) RegisterRoutes(engine *fiber.App) {
	account := engine.Group("/api/v1")

	// Login, registration, password reset, and resend are abuse-prone and need a much
	// smaller budget than the global limiter, so they share this stricter limiter.
	authLimiter := limiter.New(limiter.Config{
		Max:        5,
		Expiration: 1 * time.Minute,
		KeyGenerator: func(c fiber.Ctx) string {
			return c.IP()
		},
		LimitReached: func(c fiber.Ctx) error {
			return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{
				"error": "too many attempts, try again later",
			})
		},
	})

	account.Post("/login", authLimiter, h.Login)
	account.Post("/register", authLimiter, h.Register)
	account.Post("/activate/resend", authLimiter, h.ResendActivation)
	account.Post("/password-reset/init", authLimiter, h.PasswordResetInit)
	account.Post("/password-reset/finish", authLimiter, h.PasswordResetFinish)
	account.Post("/contact", authLimiter, h.Contact)

	account.Post("/refresh", h.Refresh)
	account.Post("/logout", h.Logout)
	account.Get("/activate", h.Activate)
}

// POST /api/v1/login
func (h *AccoutHandler) Login(c fiber.Ctx) error {
	ip := c.IP()
	ua := c.Get(fiber.HeaderUserAgent)

	var req dto.LoginRequestDTO
	if err := c.Bind().Body(&req); err != nil {
		logger.Log.Warn("login rejected: malformed body: (ip: %v, user_agent: %v)", ip, ua)
		return fiber.NewError(fiber.StatusBadRequest, "invalid request body")
	}

	resp, err := h.authService.Login(c, &req)
	if err != nil {
		logger.Log.Warn("login failed (ip: %v, user_agent: %v, username: %v, reason: %v)", ip, ua, req.Login, loginFailureReason(err))
		// Uniform 401 — never leak whether the account or the password was wrong.
		return fiber.NewError(fiber.StatusUnauthorized, "invalid credentials")
	}

	logger.Log.Debug("login succeeded (ip: %v, user_agent: %v, username: %v)", ip, ua, req.Login)

	c.Cookie(h.makeRefreshCookie(resp.RefreshToken, resp.RefreshTokenExpiresAt))

	return c.JSON(dto.LoginResponseDTO{
		AccessToken:           resp.AccessToken,
		RefreshToken:          resp.RefreshToken,
		RefreshTokenExpiresAt: resp.RefreshTokenExpiresAt,
	})
}

// loginFailureReason maps a service error to a short, non-sensitive category for logs.
// Never log err.Error() directly, since it may contain internal detail.
func loginFailureReason(err error) string {
	switch {
	case errors.Is(err, service.ErrInvalidCredentials):
		return "bad_credentials"
	case errors.Is(err, service.ErrUserNotActivated):
		return "inactive_account"
	case errors.Is(err, service.ErrUserBlocked):
		return "locked"
	default:
		return "internal"
	}
}

// POST /api/v1/refresh
func (h *AccoutHandler) Refresh(c fiber.Ctx) error {
	token, err := h.refreshTokenFrom(c)
	if err != nil {
		return err
	}

	resp, err := h.authService.RefreshToken(c, token)

	if err != nil {
		// Rotating refresh tokens: always expire the presented cookie, valid or not,
		// so a client in a bad state recovers instead of refreshing forever.
		c.Cookie(h.expireRefreshCookie())
		return fiber.NewError(fiber.StatusUnauthorized, "invalid refresh token")
	}

	c.Cookie(h.makeRefreshCookie(resp.RefreshToken, resp.RefreshTokenExpiresAt))

	return c.JSON(dto.LoginResponseDTO{
		AccessToken:           resp.AccessToken,
		RefreshToken:          resp.RefreshToken,
		RefreshTokenExpiresAt: resp.RefreshTokenExpiresAt,
	})
}

// POST /api/v1/logout
func (h *AccoutHandler) Logout(c fiber.Ctx) error {
	// Always clear the cookie, even if no token was presented — logout must be idempotent.
	defer c.Cookie(h.expireRefreshCookie())

	token, err := h.refreshTokenFrom(c)
	if err != nil {
		return err
	}

	if err := h.authService.RevokeRefreshTokens(c, token); err != nil {
		return err
	}

	return c.JSON(fiber.Map{"message": "Logged out"})
}

// POST /api/v1/register
func (h *AccoutHandler) Register(c fiber.Ctx) error {
	var req dto.RegisterRequestDTO
	if err := c.Bind().Body(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid request body")
	}

	user, err := h.authService.Register(c, req)
	if err != nil {
		return err
	}

	// h.mailer.SendActivationEmail(c, user) //nolint:errcheck // logged in service

	return c.Status(http.StatusCreated).JSON(user)
}

// GET /api/v1/activate?key=...
func (h *AccoutHandler) Activate(c fiber.Ctx) error {
	key := strings.TrimSpace(c.Query("key"))
	if key == "" {
		return fiber.NewError(fiber.StatusBadRequest, "activation key required")
	}

	user, err := h.authService.Activate(c, key)
	if err != nil {
		return err
	}

	h.mailer.SendWelcome(c, user.Email, user.LangKey, user.FirstName, user.Login) //nolint:errcheck

	return c.JSON(fiber.Map{"message": "Account activated"})
}

// POST /api/v1/activate/resend
func (h *AccoutHandler) ResendActivation(c fiber.Ctx) error {
	var req dto.EmailRequestDTO
	if err := c.Bind().Body(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid request body")
	}

	if _, err := h.authService.ResendActivation(c, req.Email); err != nil {
		return err
	}

	// Deliberately identical response whether or not the address exists.
	return c.JSON(fiber.Map{"message": "If that account needs activation, an email has been sent"})
}

// POST /api/v1/password-reset/init
func (h *AccoutHandler) PasswordResetInit(c fiber.Ctx) error {
	var req dto.EmailRequestDTO
	if err := c.Bind().Body(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid request body")
	}

	if _, err := h.authService.RequestPasswordReset(c, req.Email); err != nil {
		return err
	}

	// Same response for known and unknown addresses — otherwise this endpoint
	// is a free account-enumeration oracle.
	return c.JSON(fiber.Map{"message": "If that email is registered, a reset link has been sent"})
}

// POST /api/v1/password-reset/finish
func (h *AccoutHandler) PasswordResetFinish(c fiber.Ctx) error {
	var req dto.PasswordResetFinishDTO
	if err := c.Bind().Body(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid request body")
	}

	if _, err := h.authService.CompletePasswordReset(c, req.Key, req.NewPassword); err != nil {
		return err
	}

	return c.JSON(fiber.Map{"message": "Password reset successfully"})
}

// POST /api/v1/contact
func (h *AccoutHandler) Contact(c fiber.Ctx) error {
	var req dto.ContactRequestDTO
	if err := c.Bind().Body(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid request body")
	}

	if err := h.authService.ContactSupport(c, &req); err != nil {
		return err
	}

	return c.Status(http.StatusAccepted).JSON(fiber.Map{"message": "Contact message sent"})
}

// ── helpers ───────────────────────────────────────────────────

// refreshTokenFrom reads the refresh token from the cookie first, then the body.
func (h *AccoutHandler) refreshTokenFrom(c fiber.Ctx) (string, error) {
	token := strings.TrimSpace(c.Cookies(refreshTokenCookie))

	if token == "" {
		var req dto.RefreshRequestDTO
		if err := c.Bind().Body(&req); err != nil && !isBodyless(err) {
			return "", fiber.NewError(fiber.StatusBadRequest, "invalid request body")
		}
		token = strings.TrimSpace(req.RefreshToken)
	}

	if token == "" {
		return "", fiber.NewError(fiber.StatusUnauthorized, "refresh token required")
	}
	return token, nil
}

// isBodyless reports whether a bind error just means there was no JSON payload
// (e.g. cookie-only logout), which we must not treat as a 400.
func isBodyless(err error) bool {
	return errors.Is(err, fiber.ErrUnprocessableEntity) ||
		errors.Is(err, fiber.ErrBadRequest) ||
		err.Error() == "unsupported media type"
}

func (h *AccoutHandler) makeRefreshCookie(token string, expiresAt time.Time) *fiber.Cookie {
	return &fiber.Cookie{
		Name:     refreshTokenCookie,
		Value:    token,
		HTTPOnly: true,
		Secure:   true,
		// SameSite=None is only honored by browsers when Secure is also set.
		SameSite:    fiber.CookieSameSiteNoneMode,
		Domain:      ".ngelmak.org",
		Path:        "/api/v1",
		Expires:     expiresAt,
		MaxAge:      int(time.Until(expiresAt).Seconds()),
		SessionOnly: false,
	}
}

func (h *AccoutHandler) expireRefreshCookie() *fiber.Cookie {
	return &fiber.Cookie{
		Name:     refreshTokenCookie,
		Value:    "",
		HTTPOnly: true,
		Secure:   true,
		SameSite: fiber.CookieSameSiteNoneMode,
		Domain:   ".ngelmak.org",
		Path:     "/api/v1",
		MaxAge:   -1,
		Expires:  time.Unix(0, 0).UTC(),
	}
}

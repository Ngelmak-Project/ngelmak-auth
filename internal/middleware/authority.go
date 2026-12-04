package middleware

import (
	"errors"

	"auth.ngelmak.org/internal/security"
	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/extractors"
)

var bearer = extractors.FromAuthHeader("Bearer")

// HasAnyAuthority parses and validates the JWT bearer token, then ensures the
// caller holds at least one of the given authorities. Returns 401 if the token
// is missing or invalid, and 403 if the caller lacks every listed authority.
func HasAnyAuthority(signer *security.Signer, authorities ...security.Authority) fiber.Handler {
	return func(c fiber.Ctx) error {
		token, err := bearer.Extract(c)
		if err != nil {
			if errors.Is(err, extractors.ErrNotFound) {
				return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
					"error": "missing authorization header",
				})
			}
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"error": "invalid authorization header format",
			})
		}

		p, err := signer.ParseAccess(token)
		if err != nil {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"error": "invalid or expired token",
			})
		}

		allowed := false
		for _, a := range authorities {
			if p.HasAuthority(a) {
				allowed = true
				break
			}
		}
		if !allowed {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
				"error": "insufficient permissions",
			})
		}

		security.Store(c, p)
		return c.Next()
	}
}

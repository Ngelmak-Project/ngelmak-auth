package middleware

import (
	"errors"
	"fmt"
	"net"
	"strconv"
	"time"

	"auth.ngelmak.org/internal/dto"

	"github.com/gofiber/fiber/v3"
)

// AppError is the error contract services return. The handler maps Code to an
// HTTP status and never leaks Message when Status >= 500.
type AppError struct {
	Code    string
	Message string
	Status  int
	Err     error // wrapped cause, logged only — never serialized
}

func (e *AppError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("%s: %s", e.Code, e.Err.Error())
	}
	return e.Code + ": " + e.Message
}

func (e *AppError) Unwrap() error { return e.Err }

// New builds a client-safiberErr error with an explicit status.
func New(status int, code, message string) *AppError {
	return &AppError{Code: code, Message: message, Status: status}
}

// Wrap attaches an internal cause that will be logged but not returned.
func Wrap(err error, status int, code, message string) *AppError {
	return &AppError{Code: code, Message: message, Status: status, Err: err}
}

// ErrorHandler parses errors into a consistent JSON response.
func ErrorHandler(log func(err error, msg string, kv ...any)) fiber.ErrorHandler {
	return func(c fiber.Ctx, err error) error {
		// Already written (streamed body, hijacked conn): nothing to serialize.
		if c.Response().StatusCode() != fiber.StatusOK && c.Response().Body() != nil {
			return nil
		}

		status := fiber.StatusInternalServerError
		code := "INTERNAL_ERROR"
		message := "Internal Server Error"

		var fiberErr *fiber.Error
		var appErr *AppError

		switch {
		case errors.As(err, &fiberErr):
			status = fiberErr.Code
			code = codeForStatus(fiberErr.Code)
			message = fiberErr.Message
			// 404/405 from the router are expected noise; don't log them.
			if status >= 500 {
				log(err, "fiber error", "status", status, "path", c.Path())
			}

		case errors.As(err, &appErr):
			status = appErr.Status
			code = appErr.Code
			if status >= 500 {
				// Client gets the generic message; the real cause goes to logs.
				message = "Internal Server Error"
				log(appErr, "service error", "code", appErr.Code, "path", c.Path())
			} else {
				message = appErr.Message
			}

		default:
			// Unknown error type: treat as a bug, log with full detail.
			message = "Internal Server Error"
			log(err, "unhandled error", "path", c.Path())
		}

		return c.Status(status).JSON(dto.ErrorResponse{
			ErrorCode: code,
			Message:   message,
			Timestamp: time.Now().Unix(),
		})
	}
}

// codeForStatus turns a bare HTTP status into a stable machine-readable code.
func codeForStatus(status int) string {
	switch status {
	case fiber.StatusBadRequest:
		return "BAD_REQUEST"
	case fiber.StatusUnauthorized:
		return "UNAUTHORIZED"
	case fiber.StatusForbidden:
		return "FORBIDDEN"
	case fiber.StatusNotFound:
		return "NOT_FOUND"
	case fiber.StatusMethodNotAllowed:
		return "METHOD_NOT_ALLOWED"
	case fiber.StatusConflict:
		return "CONFLICT"
	case fiber.StatusUnprocessableEntity:
		return "VALIDATION_FAILED"
	case fiber.StatusTooManyRequests:
		return "RATE_LIMITED"
	default:
		return "HTTP_" + strconv.Itoa(status)
	}
}

// IsNetworkError reports whether err is a transport-level failure worth
// distinguishing from a logic error in dashboards.
func IsNetworkError(err error) bool {
	var ne net.Error
	return errors.As(err, &ne)
}

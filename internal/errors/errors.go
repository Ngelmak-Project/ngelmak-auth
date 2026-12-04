package errors

import (
	"errors"
	"net/http"

	"github.com/gofiber/fiber/v3"
)

// AppError carries an HTTP status + a machine readable errorKey.
type AppError struct {
	Status     int
	Message    string
	EntityName string
	ErrorKey   string
}

func (e *AppError) Error() string { return e.Message }

var (
	UserAlreadyActivated       = &AppError{http.StatusBadRequest, "User is already activated !", "user", "userAlreadyActivated"}
	UserNotActivated           = &AppError{http.StatusBadRequest, "User is not activated !", "user", "userNotActivated"}
	UserNotFound               = &AppError{http.StatusNotFound, "User not found.", "user", "userNotFound"}
	LoginAlreadyUsed           = &AppError{http.StatusBadRequest, "Login already used.", "user", "loginExists"}
	EmailAlreadyUsed           = &AppError{http.StatusBadRequest, "Email is already in use!", "user", "emailExists"}
	InvalidPassword            = &AppError{http.StatusBadRequest, "The provided password does not match with existing.", "user", "invalidPassword"}
	AuthorityNotFound          = &AppError{http.StatusNotFound, "Authority not found", "authority", "authorityNotFound"}
	UserBlocked                = &AppError{http.StatusBadRequest, "User is blocked!", "user", "userBlocked"}
	UnauthorizedResourceAccess = &AppError{http.StatusBadRequest, "User is not allowed to access resource", "resource", "unauthorizedResourceAccess"}
	TokenExpired               = errors.New("token expired")
)

// Err returns a *fiber.Error suitable for c.Status().SendString or c.JSON().
func (e *AppError) FiberError() *fiber.Error {
	return fiber.NewError(e.Status, e.Message)
}

package pkg

import (
	"errors"
	"fmt"
	"net/http"
)

type AppError struct {
	StatusCode int
	Code       string
	Message    string
	Err        error
}

func (e *AppError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("%s: %s (%v)", e.Code, e.Message, e.Err)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func (e *AppError) Unwrap() error {
	return e.Err
}

func NewAppError(status int, code, message string, err error) *AppError {
	return &AppError{
		StatusCode: status,
		Code:       code,
		Message:    message,
		Err:        err,
	}
}

func ErrBadRequest(message string, err error) *AppError {
	return NewAppError(http.StatusBadRequest, "BAD_REQUEST", message, err)
}

func ErrUnauthorized(message string) *AppError {
	return NewAppError(http.StatusUnauthorized, "UNAUTHORIZED", message, nil)
}

func ErrNotFound(message string) *AppError {
	return NewAppError(http.StatusNotFound, "NOT_FOUND", message, nil)
}

func ErrPayloadTooLarge(message string) *AppError {
	return NewAppError(http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", message, nil)
}

func ErrUnsupportedMedia(message string) *AppError {
	return NewAppError(http.StatusUnsupportedMediaType, "UNSUPPORTED_MEDIA_TYPE", message, nil)
}

func ErrRateLimited(message string) *AppError {
	return NewAppError(http.StatusTooManyRequests, "RATE_LIMITED", message, nil)
}

func ErrInternal(message string, err error) *AppError {
	return NewAppError(http.StatusInternalServerError, "INTERNAL_ERROR", message, err)
}

func AsAppError(err error) (*AppError, bool) {
	var appErr *AppError
	if errors.As(err, &appErr) {
		return appErr, true
	}
	return nil, false
}

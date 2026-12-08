package domain

import (
	"errors"
	"net/http"
)

type AppError struct {
	HTTPStatus int            `json:"-"`
	Code       string         `json:"code"`
	Message    string         `json:"message"`
	Details    map[string]any `json:"details,omitempty"`
}

func (e *AppError) Error() string {
	return e.Code + ": " + e.Message
}

func NewValidationError(msg string) *AppError {
	return &AppError{
		HTTPStatus: http.StatusUnprocessableEntity,
		Code:       "VALIDASI_GAGAL",
		Message:    msg,
	}
}

func NewConflictError(code, msg string) *AppError {
	return &AppError{
		HTTPStatus: http.StatusConflict,
		Code:       code,
		Message:    msg,
	}
}

func NewForbiddenError(msg string) *AppError {
	return &AppError{
		HTTPStatus: http.StatusForbidden,
		Code:       "AKSES_DITOLAK",
		Message:    msg,
	}
}

func AsAppError(err error) (*AppError, bool) {
	var appErr *AppError
	if errors.As(err, &appErr) {
		return appErr, true
	}
	return nil, false
}

func NewNotFoundError(msg string) *AppError {
	return &AppError{
		HTTPStatus: http.StatusNotFound,
		Code:       "TIDAK_DITEMUKAN",
		Message:    msg,
	}
}
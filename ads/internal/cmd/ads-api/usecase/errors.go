package usecase

import (
	"errors"
	"strings"
	"time"

	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
)

var (
	// ErrNotFound is returned when the requested ad does not exist.
	ErrNotFound = errors.New("ad not found")
	// ErrForbidden is returned when the caller is not allowed to act on the requested ad.
	ErrForbidden = errors.New("forbidden")
	// ErrInvalidInput is returned when the request breaks a rule. The error is an InvalidInputError, which lists every invalid field.
	ErrInvalidInput = errors.New("invalid input")
)

// FieldError tells why one field of the request is invalid.
type FieldError struct {
	Field   string
	Message string
}

// InvalidInputError is returned when the request breaks one or more rules. It matches ErrInvalidInput with errors.Is.
type InvalidInputError struct {
	Fields []FieldError
}

// Error implements the error interface.
func (e InvalidInputError) Error() string {
	messages := make([]string, len(e.Fields))
	for i, f := range e.Fields {
		messages[i] = f.Field + " " + f.Message
	}

	return "invalid input: " + strings.Join(messages, ", ")
}

// Is makes errors.Is(err, ErrInvalidInput) true for any InvalidInputError.
func (e InvalidInputError) Is(target error) bool {
	return target == ErrInvalidInput
}

// QuotaExceededError is returned when the user reached the ads creation quota.
type QuotaExceededError struct {
	RetryAt time.Time
}

// Error implements the error interface.
func (e QuotaExceededError) Error() string {
	return "ads creation quota exceeded, retry at " + e.RetryAt.UTC().Format(time.RFC3339)
}

func fromDAO(err error) error {
	if errors.Is(err, adsdao.ErrNotFound) {
		return ErrNotFound
	}

	return err
}

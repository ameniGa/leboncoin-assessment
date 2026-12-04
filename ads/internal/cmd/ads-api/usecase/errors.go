package usecase

import (
	"errors"
	"time"

	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
)

var (
	// ErrNotFound is returned when the requested ad does not exist.
	ErrNotFound = errors.New("ad not found")
	// ErrForbidden is returned when the caller is not allowed to act on the requested ad.
	ErrForbidden = errors.New("forbidden")
)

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

package dao

import (
	"context"
	"time"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
)

// Store reads and writes ads. It is implemented both by the DAO, where every call is its own transaction, and by a Tx opened from it.
type Store interface {
	// CreateAd inserts an ad and returns its generated identifier.
	CreateAd(ctx context.Context, req CreateAdRequest) (domain.AdID, error)
	// GetAdByID returns a single ad, or ErrNotFound.
	GetAdByID(ctx context.Context, id domain.AdID) (domain.Ad, error)
	// SearchAds returns the ads matching the filters with pagination.
	SearchAds(ctx context.Context, req SearchAdsRequest) ([]domain.Ad, error)
	// DeleteAd soft deletes a single ad, or returns ErrNotFound.
	DeleteAd(ctx context.Context, id domain.AdID) error
	// CreateImport records the ads created by a bulk import under its idempotency key, or returns ErrImportExists.
	CreateImport(ctx context.Context, ownerID domain.UserID, idempotencyKey string, adIDs []domain.AdID) error
	// GetImportAdIDs returns the identifiers of the ads created by a recorded import, or ErrNotFound.
	GetImportAdIDs(ctx context.Context, ownerID domain.UserID, idempotencyKey string) ([]domain.AdID, error)
	// ListAdsTimes returns when the owner created each ad since the given time, excluding imported ads.
	ListAdsTimes(ctx context.Context, ownerID domain.UserID, since time.Time, limit int) ([]time.Time, error)
}

// DAO stores and retrieves ads.
type DAO interface {
	Store
	// Begin opens a transaction. Every call made on the returned Tx is part of it, and the caller must end it with Commit or Rollback.
	Begin(ctx context.Context) (Tx, error)
}

// Tx is a Store scoped to an opened transaction.
type Tx interface {
	Store
	// Commit applies every change made through the transaction.
	Commit() error
	// Rollback discards every change made through the transaction. Calling it on an already committed transaction does nothing, so `defer func() { _ = tx.Rollback() }()` is a safe guard.
	Rollback() error
	// LockOwner waits until no other transaction holds the lock of this owner, then holds it until the transaction ends. Transactions that take it for the same owner run one after the other.
	LockOwner(ctx context.Context, ownerID domain.UserID) error
}

// SearchAdsRequest describes an ad search. Nil pointers and empty strings mean "no filter on this field".
type SearchAdsRequest struct {
	OwnerID       domain.UserID
	MinPriceCents int64
	MaxPriceCents int64
	Title         string
	AfterID       domain.AdID
	Limit         int
}

// CreateAdRequest carries the data needed to create an ad.
type CreateAdRequest struct {
	Title      string
	PriceCents int64
	PhotoURL   string
	OwnerID    domain.UserID
	// Imported marks an ad created by a bulk import, which the publication quota does not count.
	Imported bool
}

const (
	// ErrNotFound is returned when no ad matches the requested identifier.
	ErrNotFound sentinelError = "ad not found"
	// ErrUnknownOwner is returned when an ad references a user that does not exist.
	ErrUnknownOwner sentinelError = "unknown owner"
	// ErrImportExists is returned when an idempotency key was already used for a bulk import.
	ErrImportExists sentinelError = "import already exists"
)

type sentinelError string

// Error implements the error interface.
func (e sentinelError) Error() string { return string(e) }

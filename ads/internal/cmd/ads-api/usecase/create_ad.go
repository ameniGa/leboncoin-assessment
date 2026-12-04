package usecase

import (
	"context"
	"fmt"
	"time"

	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
)

type (
	// CreateAdFunc creates an ad owned by the calling user.
	CreateAdFunc func(ctx context.Context, req CreateAdRequest) (domain.AdID, error)

	// CreateAdRequest describes the ad to create. OwnerID is the authenticated user: a caller can never create an ad on behalf of someone else.
	CreateAdRequest struct {
		Title      string
		PriceCents int64
		PhotoURL   string
		OwnerID    domain.UserID
	}

	// CreationQuota bounds how many ads a user can create one by one (not imported) over a rolling window.
	CreationQuota struct {
		Enabled bool
		Limit   int
		Window  time.Duration
	}

	// QuotaExceededError is returned when the user reached the creation quota.
	QuotaExceededError struct {
		RetryAt time.Time
	}

	createAd struct {
		adDAO adsdao.DAO
		quota CreationQuota
		now   func() time.Time
	}
)

// Error implements the error interface.
func (e QuotaExceededError) Error() string {
	return "creation quota exceeded, retry at " + e.RetryAt.UTC().Format(time.RFC3339)
}

// NewCreateAdFunc returns a CreateAdFunc backed by the given DAO, enforcing the given quota.
func NewCreateAdFunc(adDAO adsdao.DAO, quota CreationQuota) (CreateAdFunc, error) {
	if quota.Enabled && (quota.Limit <= 0 || quota.Window <= 0) {
		return nil, fmt.Errorf("invalid ads creation quota %+v: limit and window must be positive", quota)
	}

	return createAd{adDAO: adDAO, quota: quota, now: time.Now}.createAd, nil
}

func (uc createAd) createAd(ctx context.Context, req CreateAdRequest) (domain.AdID, error) {
	if !uc.quota.Enabled {
		adID, err := uc.adDAO.CreateAd(ctx, adsdao.CreateAdRequest{
			Title:      req.Title,
			PriceCents: req.PriceCents,
			PhotoURL:   req.PhotoURL,
			OwnerID:    req.OwnerID,
		})
		if err != nil {
			return 0, fmt.Errorf("unable to create ad: %w", err)
		}

		return adID, nil
	}

	tx, err := uc.adDAO.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("unable to create ad: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := tx.LockOwner(ctx, req.OwnerID); err != nil {
		return 0, fmt.Errorf("unable to create ad: %w", err)
	}

	adsTimes, err := tx.ListAdsTimes(ctx, req.OwnerID, uc.now().Add(-uc.quota.Window), uc.quota.Limit)
	if err != nil {
		return 0, fmt.Errorf("unable to create ad: %w", err)
	}

	if len(adsTimes) >= uc.quota.Limit {
		return 0, fmt.Errorf("unable to create ad: %w", QuotaExceededError{RetryAt: adsTimes[uc.quota.Limit-1].Add(uc.quota.Window)})
	}

	adID, err := tx.CreateAd(ctx, adsdao.CreateAdRequest{
		Title:      req.Title,
		PriceCents: req.PriceCents,
		PhotoURL:   req.PhotoURL,
		OwnerID:    req.OwnerID,
	})
	if err != nil {
		return 0, fmt.Errorf("unable to create ad: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("unable to create ad: %w", err)
	}

	return adID, nil
}

package usecase

import (
	"context"
	"errors"
	"fmt"

	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
)

type (
	// ImportAdsFunc creates several ads owned by the calling user. It fails with ErrInvalidInput, listing every invalid ad, when any ad breaks a rule: then none is created.
	ImportAdsFunc func(ctx context.Context, req ImportAdsRequest) ([]domain.AdID, error)

	// ImportAdsRequest describes a bulk import.
	ImportAdsRequest struct {
		OwnerID        domain.UserID
		IdempotencyKey string
		Ads            []ImportedAd
	}

	// ImportedAd is one ad of a bulk import.
	ImportedAd struct {
		Title      string
		PriceCents int64
		PhotoURL   string
	}

	importAds struct {
		adDAO adsdao.DAO
	}
)

// NewImportAdsFunc returns an ImportAdsFunc backed by the given DAO.
func NewImportAdsFunc(adDAO adsdao.DAO) ImportAdsFunc {
	return importAds{adDAO: adDAO}.importAds
}

func (uc importAds) importAds(ctx context.Context, req ImportAdsRequest) ([]domain.AdID, error) {
	if err := invalidInput(validateImport(req.Ads)); err != nil {
		return nil, fmt.Errorf("unable to import ads: %w", err)
	}

	if req.IdempotencyKey == "" {
		ids, err := uc.createAll(ctx, req)
		if err != nil {
			return nil, fmt.Errorf("unable to import ads: %w", err)
		}

		return ids, nil
	}

	ids, err := uc.adDAO.GetImportAdIDs(ctx, req.OwnerID, req.IdempotencyKey)
	if err == nil {
		return ids, nil
	}

	if !errors.Is(err, adsdao.ErrNotFound) {
		return nil, fmt.Errorf("unable to import ads: %w", err)
	}

	ids, err = uc.createAll(ctx, req)
	if errors.Is(err, adsdao.ErrImportExists) {
		ids, err = uc.adDAO.GetImportAdIDs(ctx, req.OwnerID, req.IdempotencyKey)
	}

	if err != nil {
		return nil, fmt.Errorf("unable to import ads: %w", err)
	}

	return ids, nil
}

func (uc importAds) createAll(ctx context.Context, req ImportAdsRequest) ([]domain.AdID, error) {
	tx, err := uc.adDAO.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	ids := make([]domain.AdID, 0, len(req.Ads))
	for i, ad := range req.Ads {
		id, err := tx.CreateAd(ctx, adsdao.CreateAdRequest{
			Title:      ad.Title,
			PriceCents: ad.PriceCents,
			PhotoURL:   ad.PhotoURL,
			OwnerID:    req.OwnerID,
			Imported:   true,
		})
		if err != nil {
			return nil, fmt.Errorf("ad %d: %w", i, err)
		}

		ids = append(ids, id)
	}

	if req.IdempotencyKey != "" {
		if err := tx.CreateImport(ctx, req.OwnerID, req.IdempotencyKey, ids); err != nil {
			return nil, err
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return ids, nil
}

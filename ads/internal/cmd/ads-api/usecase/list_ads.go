package usecase

import (
	"context"
	"fmt"

	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
)

const (
	// DefaultListLimit is the default page size.
	DefaultListLimit = 20
	// MaxListLimit is the max allowed page size.
	MaxListLimit = 100
)

type (
	// ListAdsFunc returns a page of the ads matching the filters, most recently created first.
	ListAdsFunc func(ctx context.Context, req ListAdsRequest) (ListAdsPage, error)

	// ListAdsRequest describes which ads to return.
	ListAdsRequest struct {
		OwnerID       domain.UserID
		MinPriceCents int64
		MaxPriceCents int64
		Title         string
		AfterID       domain.AdID
		Limit         int
	}

	// ListAdsPage is one page of ads.
	ListAdsPage struct {
		Ads         []domain.Ad
		NextAfterID domain.AdID
	}

	listAds struct {
		adDAO adsdao.DAO
	}
)

// NewListAdsFunc returns a new ListAdsFunc.
func NewListAdsFunc(adDAO adsdao.DAO) ListAdsFunc {
	return listAds{adDAO: adDAO}.listAds
}

func (uc listAds) listAds(ctx context.Context, req ListAdsRequest) (ListAdsPage, error) {
	if req.Limit < 1 || req.Limit > MaxListLimit {
		return ListAdsPage{}, fmt.Errorf("unable to search ads: %w", InvalidInputError{Fields: []FieldError{
			{Field: "limit", Message: fmt.Sprintf("must be between 1 and %d", MaxListLimit)},
		}})
	}

	ads, err := uc.adDAO.SearchAds(ctx, adsdao.SearchAdsRequest{
		OwnerID:       req.OwnerID,
		MinPriceCents: req.MinPriceCents,
		MaxPriceCents: req.MaxPriceCents,
		Title:         req.Title,
		AfterID:       req.AfterID,
		Limit:         req.Limit + 1,
	})
	if err != nil {
		return ListAdsPage{}, fmt.Errorf("unable to search ads: %w", err)
	}

	if len(ads) <= req.Limit {
		return ListAdsPage{Ads: ads}, nil
	}

	ads = ads[:req.Limit]

	return ListAdsPage{Ads: ads, NextAfterID: ads[len(ads)-1].ID}, nil
}

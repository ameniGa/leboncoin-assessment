package usecase

import (
	"context"
	"errors"
	"fmt"

	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
)

// ErrForbidden is returned when the caller is not allowed to act on the requested ad.
var ErrForbidden = errors.New("forbidden")

type (
	// DeleteAdFunc deletes an ad on behalf of the calling user. It fails with dao.ErrNotFound when no ad matches the identifier, and with ErrForbidden when the caller does not own the ad.
	DeleteAdFunc func(ctx context.Context, req DeleteAdRequest) error

	// DeleteAdRequest describes the ad to delete. CallerID is the authenticated user: only the owner of an ad can delete it.
	DeleteAdRequest struct {
		ID       domain.AdID
		CallerID domain.UserID
	}

	deleteAd struct {
		adDAO adsdao.DAO
	}
)

// NewDeleteAdFunc returns a DeleteAdFunc backed by the given DAO.
func NewDeleteAdFunc(adDAO adsdao.DAO) DeleteAdFunc {
	return deleteAd{adDAO: adDAO}.deleteAd
}

func (uc deleteAd) deleteAd(ctx context.Context, req DeleteAdRequest) error {
	ad, err := uc.adDAO.GetAdByID(ctx, req.ID)
	if err != nil {
		return fmt.Errorf("unable to delete ad %s: %w", req.ID, err)
	}

	if ad.UserID != req.CallerID {
		return fmt.Errorf("unable to delete ad %s: %w", req.ID, ErrForbidden)
	}

	if err := uc.adDAO.DeleteAd(ctx, req.ID); err != nil {
		return fmt.Errorf("unable to delete ad %s: %w", req.ID, err)
	}

	return nil
}

package usecase

import (
	"context"
	"fmt"
	"log/slog"

	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
	usersclient "github.mpi-internal.com/leboncoin/backend-hiring-assessment/users/pkg"
)

type (
	// GetAdByIDFunc returns a single ad. It fails with ErrNotFound when no ad matches the identifier.
	GetAdByIDFunc func(ctx context.Context, id domain.AdID) (AdWithOwner, error)

	// AdWithOwner is an ad enriched with information about its owner.
	AdWithOwner struct {
		domain.Ad
		Username *string
	}

	// UserGetter fetches a single user from the users service.
	UserGetter interface {
		GetUserByID(ctx context.Context, userID domain.UserID) (usersclient.User, error)
	}

	getAdByID struct {
		adDAO      adsdao.DAO
		userGetter UserGetter
	}
)

// NewGetAdByIDFunc returns a GetAdByIDFunc backed by the given DAO and users service.
func NewGetAdByIDFunc(adDAO adsdao.DAO, userGetter UserGetter) GetAdByIDFunc {
	return getAdByID{adDAO: adDAO, userGetter: userGetter}.getAdByID
}

func (uc getAdByID) getAdByID(ctx context.Context, id domain.AdID) (AdWithOwner, error) {
	found, err := uc.adDAO.GetAdByID(ctx, id)
	if err != nil {
		return AdWithOwner{}, fmt.Errorf("unable to get ad %s: %w", id, fromDAO(err))
	}

	result := AdWithOwner{Ad: found}

	owner, err := uc.userGetter.GetUserByID(ctx, found.UserID)
	if err != nil {
		slog.WarnContext(ctx, "unable to resolve user", "ad_id", id.String(), "user_id", found.UserID.String(), "error", err)

		return result, nil
	}

	result.Username = &owner.Nickname

	return result, nil
}

// TODO: remove this code
// func (uc getAdByID) getAdByIDLegacy(ctx context.Context, id model.AdID) (model.Ad, error) {
// 	ads, err := uc.adDAO.SearchAds(ctx, adsdao.SearchAdsRequest{})
// 	if err != nil {
// 		return model.Ad{}, fmt.Errorf("unable to list ads: %w", err)
// 	}
//
// 	for _, ad := range ads {
// 		if ad.ID == id {
// 			return ad, nil
// 		}
// 	}
//
// 	return model.Ad{}, adsdao.ErrNotFound
// }

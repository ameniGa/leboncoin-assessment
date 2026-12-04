package usecase_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao/mock"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
)

func TestListAds(t *testing.T) {
	ctx := context.Background()

	t.Run("nominal", func(t *testing.T) {
		t.Run("returns all matching ads", func(t *testing.T) {
			m := mock.New(t)
			want := []domain.Ad{
				{ID: 1, Title: "bike", Price: 5000, UserID: "user-1"},
				{ID: 2, Title: "scooter", Price: 12000, UserID: "user-2"},
			}
			req := adsdao.SearchAdsRequest{Title: "bike", Limit: 21}
			m.On("SearchAds", ctx, req).Return(want, nil)

			got, err := usecase.NewListAdsFunc(m)(ctx, usecase.ListAdsRequest{Title: "bike", Limit: 20})

			require.NoError(t, err)
			assert.Equal(t, usecase.ListAdsPage{Ads: want}, got)
		})

		t.Run("returns empty slice when no ads match", func(t *testing.T) {
			m := mock.New(t)
			m.On("SearchAds", ctx, adsdao.SearchAdsRequest{Title: "ufo", Limit: 21}).Return(nil, nil)

			got, err := usecase.NewListAdsFunc(m)(ctx, usecase.ListAdsRequest{Title: "ufo", Limit: 20})

			require.NoError(t, err)
			assert.Nil(t, got.Ads)
		})
	})

	t.Run("wraps DAO errors", func(t *testing.T) {
		m := mock.New(t)
		dbErr := errors.New("connection reset")
		m.On("SearchAds", ctx, adsdao.SearchAdsRequest{Limit: 21}).Return(nil, dbErr)

		_, err := usecase.NewListAdsFunc(m)(ctx, usecase.ListAdsRequest{Limit: 20})

		require.Error(t, err)
		assert.ErrorIs(t, err, dbErr)
	})

	t.Run("returns the next page cursor when there are more ads", func(t *testing.T) {
		m := mock.New(t)
		ads := []domain.Ad{{ID: 30}, {ID: 20}, {ID: 10}}
		m.On("SearchAds", ctx, adsdao.SearchAdsRequest{Limit: 3}).Return(ads, nil)

		got, err := usecase.NewListAdsFunc(m)(ctx, usecase.ListAdsRequest{Limit: 2})

		require.NoError(t, err)
		assert.Equal(t, usecase.ListAdsPage{Ads: ads[:2], NextAfterID: 20}, got)
	})

	t.Run("rejects an invalid limit", func(t *testing.T) {
		_, err := usecase.NewListAdsFunc(mock.New(t))(ctx, usecase.ListAdsRequest{Limit: 0})

		assert.ErrorIs(t, err, usecase.ErrInvalidInput)
	})
}

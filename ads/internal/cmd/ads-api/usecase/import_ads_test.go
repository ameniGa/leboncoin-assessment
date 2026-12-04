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

func TestImportAds(t *testing.T) {
	ctx := context.Background()

	bike := usecase.ImportedAd{Title: "bike", PriceCents: 5000, PhotoURL: "https://example.com/bike.jpg"}
	car := usecase.ImportedAd{Title: "car", PriceCents: 200000, PhotoURL: "https://example.com/car.jpg"}
	req := usecase.ImportAdsRequest{OwnerID: "user-1", IdempotencyKey: "key-1", Ads: []usecase.ImportedAd{bike, car}}

	daoAd := func(ad usecase.ImportedAd) adsdao.CreateAdRequest {
		return adsdao.CreateAdRequest{Title: ad.Title, PriceCents: ad.PriceCents, PhotoURL: ad.PhotoURL, OwnerID: "user-1", Imported: true}
	}

	t.Run("returns the first import's identifiers without creating anything when the key was already used", func(t *testing.T) {
		m := mock.New(t)
		m.On("GetImportAdIDs", ctx, domain.UserID("user-1"), "key-1").Return([]domain.AdID{10, 11}, nil).Once()

		got, err := usecase.NewImportAdsFunc(m)(ctx, req)

		require.NoError(t, err)
		assert.Equal(t, []domain.AdID{10, 11}, got)
		m.AssertNotCalled(t, "Begin")
		m.AssertNotCalled(t, "CreateAd")
	})

	t.Run("returns error without creating anything when the lookup fails", func(t *testing.T) {
		m := mock.New(t)
		boom := errors.New("db down")
		m.On("GetImportAdIDs", ctx, domain.UserID("user-1"), "key-1").Return(nil, boom).Once()

		_, err := usecase.NewImportAdsFunc(m)(ctx, req)

		assert.ErrorIs(t, err, boom)
		m.AssertNotCalled(t, "Begin")
	})

	t.Run("without a key, creates every ad in one transaction and records no import", func(t *testing.T) {
		m := mock.New(t)
		m.On("Begin", ctx).Return(nil).Once()
		m.On("CreateAd", ctx, daoAd(bike)).Return(domain.AdID(10), nil).Once()
		m.On("CreateAd", ctx, daoAd(car)).Return(domain.AdID(11), nil).Once()
		m.On("Commit").Return(nil).Once()
		m.On("Rollback").Return(nil)

		noKey := req
		noKey.IdempotencyKey = ""
		got, err := usecase.NewImportAdsFunc(m)(ctx, noKey)

		require.NoError(t, err)
		assert.Equal(t, []domain.AdID{10, 11}, got)
		m.AssertNotCalled(t, "GetImportAdIDs")
		m.AssertNotCalled(t, "CreateImport")
	})

	t.Run("without a key, rolls back every ad when one cannot be created", func(t *testing.T) {
		m := mock.New(t)
		boom := errors.New("db down")
		m.On("Begin", ctx).Return(nil).Once()
		m.On("CreateAd", ctx, daoAd(bike)).Return(domain.AdID(10), nil).Once()
		m.On("CreateAd", ctx, daoAd(car)).Return(domain.AdID(0), boom).Once()
		m.On("Rollback").Return(nil).Once()

		noKey := req
		noKey.IdempotencyKey = ""
		_, err := usecase.NewImportAdsFunc(m)(ctx, noKey)

		assert.ErrorIs(t, err, boom)
		m.AssertNotCalled(t, "Commit")
	})

	t.Run("creates every ad and records the import in one transaction", func(t *testing.T) {
		m := mock.New(t)
		m.On("GetImportAdIDs", ctx, domain.UserID("user-1"), "key-1").Return(nil, adsdao.ErrNotFound).Once()
		m.On("Begin", ctx).Return(nil).Once()
		m.On("CreateAd", ctx, daoAd(bike)).Return(domain.AdID(10), nil).Once()
		m.On("CreateAd", ctx, daoAd(car)).Return(domain.AdID(11), nil).Once()
		m.On("CreateImport", ctx, domain.UserID("user-1"), "key-1", []domain.AdID{10, 11}).Return(nil).Once()
		m.On("Commit").Return(nil).Once()
		m.On("Rollback").Return(nil)

		got, err := usecase.NewImportAdsFunc(m)(ctx, req)

		require.NoError(t, err)
		assert.Equal(t, []domain.AdID{10, 11}, got)
	})

	t.Run("rolls back every ad when one cannot be created", func(t *testing.T) {
		m := mock.New(t)
		m.On("GetImportAdIDs", ctx, domain.UserID("user-1"), "key-1").Return(nil, adsdao.ErrNotFound).Once()
		boom := errors.New("db down")
		m.On("Begin", ctx).Return(nil).Once()
		m.On("CreateAd", ctx, daoAd(bike)).Return(domain.AdID(10), nil).Once()
		m.On("CreateAd", ctx, daoAd(car)).Return(domain.AdID(0), boom).Once()
		m.On("Rollback").Return(nil).Once()

		_, err := usecase.NewImportAdsFunc(m)(ctx, req)

		assert.ErrorIs(t, err, boom)
		m.AssertNotCalled(t, "CreateImport")
		m.AssertNotCalled(t, "Commit")
	})

	t.Run("rolls back and returns the winner's identifiers when a concurrent import used the same key", func(t *testing.T) {
		m := mock.New(t)
		m.On("GetImportAdIDs", ctx, domain.UserID("user-1"), "key-1").Return(nil, adsdao.ErrNotFound).Once()
		m.On("Begin", ctx).Return(nil).Once()
		m.On("CreateAd", ctx, daoAd(bike)).Return(domain.AdID(20), nil).Once()
		m.On("CreateAd", ctx, daoAd(car)).Return(domain.AdID(21), nil).Once()
		m.On("CreateImport", ctx, domain.UserID("user-1"), "key-1", []domain.AdID{20, 21}).
			Return(adsdao.ErrImportExists).Once()
		m.On("Rollback").Return(nil).Once()
		m.On("GetImportAdIDs", ctx, domain.UserID("user-1"), "key-1").Return([]domain.AdID{10, 11}, nil).Once()

		got, err := usecase.NewImportAdsFunc(m)(ctx, req)

		require.NoError(t, err)
		assert.Equal(t, []domain.AdID{10, 11}, got)
		m.AssertNotCalled(t, "Commit")
	})

	t.Run("returns error when the first import's identifiers cannot be read", func(t *testing.T) {
		m := mock.New(t)
		m.On("GetImportAdIDs", ctx, domain.UserID("user-1"), "key-1").Return(nil, adsdao.ErrNotFound).Once()
		boom := errors.New("db down")
		m.On("Begin", ctx).Return(nil).Once()
		m.On("CreateAd", ctx, daoAd(bike)).Return(domain.AdID(20), nil).Once()
		m.On("CreateAd", ctx, daoAd(car)).Return(domain.AdID(21), nil).Once()
		m.On("CreateImport", ctx, domain.UserID("user-1"), "key-1", []domain.AdID{20, 21}).
			Return(adsdao.ErrImportExists).Once()
		m.On("Rollback").Return(nil).Once()
		m.On("GetImportAdIDs", ctx, domain.UserID("user-1"), "key-1").Return(nil, boom).Once()

		_, err := usecase.NewImportAdsFunc(m)(ctx, req)

		assert.ErrorIs(t, err, boom)
	})

	t.Run("returns error when the transaction cannot be opened", func(t *testing.T) {
		m := mock.New(t)
		m.On("GetImportAdIDs", ctx, domain.UserID("user-1"), "key-1").Return(nil, adsdao.ErrNotFound).Once()
		boom := errors.New("db down")
		m.On("Begin", ctx).Return(boom).Once()

		_, err := usecase.NewImportAdsFunc(m)(ctx, req)

		assert.ErrorIs(t, err, boom)
	})

	t.Run("returns error when the commit fails", func(t *testing.T) {
		m := mock.New(t)
		m.On("GetImportAdIDs", ctx, domain.UserID("user-1"), "key-1").Return(nil, adsdao.ErrNotFound).Once()
		boom := errors.New("db down")
		m.On("Begin", ctx).Return(nil).Once()
		m.On("CreateAd", ctx, daoAd(bike)).Return(domain.AdID(10), nil).Once()
		m.On("CreateAd", ctx, daoAd(car)).Return(domain.AdID(11), nil).Once()
		m.On("CreateImport", ctx, domain.UserID("user-1"), "key-1", []domain.AdID{10, 11}).Return(nil).Once()
		m.On("Commit").Return(boom).Once()
		m.On("Rollback").Return(nil).Once()

		_, err := usecase.NewImportAdsFunc(m)(ctx, req)

		assert.ErrorIs(t, err, boom)
	})
}

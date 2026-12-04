package usecase_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	mockdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao/mock"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
)

func TestDeleteAd(t *testing.T) {
	ctx := context.Background()
	id := domain.AdID(42)
	owned := domain.Ad{ID: id, Title: "bike", UserID: "user-1"}
	req := usecase.DeleteAdRequest{ID: id, CallerID: "user-1"}

	t.Run("nominal", func(t *testing.T) {
		m := mockdao.New(t)
		m.On("GetAdByID", ctx, id).Return(owned, nil)
		m.On("DeleteAd", ctx, id).Return(nil)

		err := usecase.NewDeleteAdFunc(m)(ctx, req)

		require.NoError(t, err)
	})

	t.Run("error ad not found", func(t *testing.T) {
		m := mockdao.New(t)
		m.On("GetAdByID", ctx, id).Return(domain.Ad{}, adsdao.ErrNotFound)

		err := usecase.NewDeleteAdFunc(m)(ctx, req)

		assert.ErrorIs(t, err, usecase.ErrNotFound)
	})

	t.Run("error caller is not the owner", func(t *testing.T) {
		m := mockdao.New(t)
		m.On("GetAdByID", ctx, id).Return(owned, nil)

		err := usecase.NewDeleteAdFunc(m)(ctx, usecase.DeleteAdRequest{ID: id, CallerID: "user-2"})

		assert.ErrorIs(t, err, usecase.ErrForbidden)
		m.AssertNotCalled(t, "DeleteAd")
	})

	t.Run("error ad deleted concurrently", func(t *testing.T) {
		m := mockdao.New(t)
		m.On("GetAdByID", ctx, id).Return(owned, nil)
		m.On("DeleteAd", ctx, id).Return(adsdao.ErrNotFound)

		err := usecase.NewDeleteAdFunc(m)(ctx, req)

		assert.ErrorIs(t, err, usecase.ErrNotFound)
	})

	t.Run("error from dao on delete", func(t *testing.T) {
		m := mockdao.New(t)
		dbErr := errors.New("connection reset")
		m.On("GetAdByID", ctx, id).Return(owned, nil)
		m.On("DeleteAd", ctx, id).Return(dbErr)

		err := usecase.NewDeleteAdFunc(m)(ctx, req)

		assert.ErrorIs(t, err, dbErr)
	})
}

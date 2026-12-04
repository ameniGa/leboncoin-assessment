package usecase_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	mockdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao/mock"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
	usersclient "github.mpi-internal.com/leboncoin/backend-hiring-assessment/users/pkg"
	usersapi "github.mpi-internal.com/leboncoin/backend-hiring-assessment/users/pkg/api"
	mockusers "github.mpi-internal.com/leboncoin/backend-hiring-assessment/users/pkg/mock"
)

func TestGetAdByID(t *testing.T) {
	ctx := context.Background()
	id := domain.AdID(42)
	ad := domain.Ad{ID: id, Title: "bike", Price: 5000, UserID: "user-1"}

	t.Run("nominal", func(t *testing.T) {
		m := mockdao.New(t)
		users := mockusers.New(t)
		m.On("GetAdByID", ctx, id).Return(ad, nil)
		users.On("GetUserByID", ctx, ad.UserID).Return(usersclient.User{UserID: ad.UserID, Nickname: "alice"}, nil)

		got, err := usecase.NewGetAdByIDFunc(m, users)(ctx, id)

		require.NoError(t, err)
		assert.Equal(t, ad, got.Ad)
		require.NotNil(t, got.Username)
		assert.Equal(t, "alice", *got.Username)
	})

	t.Run("returns the ad without username when the owner is unknown", func(t *testing.T) {
		m := mockdao.New(t)
		users := mockusers.New(t)
		m.On("GetAdByID", ctx, id).Return(ad, nil)
		users.On("GetUserByID", ctx, ad.UserID).Return(usersclient.User{}, usersapi.ErrNotFound)

		got, err := usecase.NewGetAdByIDFunc(m, users)(ctx, id)

		require.NoError(t, err)
		assert.Equal(t, ad, got.Ad)
		assert.Nil(t, got.Username)
	})

	t.Run("returns the ad without username when the users service fails", func(t *testing.T) {
		m := mockdao.New(t)
		users := mockusers.New(t)
		m.On("GetAdByID", ctx, id).Return(ad, nil)
		users.On("GetUserByID", ctx, ad.UserID).Return(usersclient.User{}, errors.New("identity service answered 503"))

		got, err := usecase.NewGetAdByIDFunc(m, users)(ctx, id)

		require.NoError(t, err)
		assert.Equal(t, ad, got.Ad)
		assert.Nil(t, got.Username)
	})

	t.Run("error no ad found", func(t *testing.T) {
		invalidID := domain.AdID(99)
		m := mockdao.New(t)
		m.On("GetAdByID", ctx, invalidID).Return(domain.Ad{}, adsdao.ErrNotFound)
		users := mockusers.New(t)

		_, err := usecase.NewGetAdByIDFunc(m, users)(ctx, invalidID)

		assert.ErrorIs(t, err, usecase.ErrNotFound)
		users.AssertNotCalled(t, "GetUserByID")
	})

	t.Run("error from dao", func(t *testing.T) {
		m := mockdao.New(t)
		users := mockusers.New(t)
		dbErr := errors.New("connection reset")
		m.On("GetAdByID", ctx, mock.Anything).Return(domain.Ad{}, dbErr)

		_, err := usecase.NewGetAdByIDFunc(m, users)(ctx, 1)

		assert.ErrorIs(t, err, dbErr)
		users.AssertNotCalled(t, "GetUserByID")
	})
}

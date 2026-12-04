package usecase_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	testifymock "github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao/mock"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
)

func TestCreateAd(t *testing.T) {
	ctx := context.Background()

	ucReq := usecase.CreateAdRequest{
		Title:      "mountain bike",
		PriceCents: 15000,
		PhotoURL:   "https://example.com/bike.jpg",
		OwnerID:    "user-1",
	}
	daoReq := adsdao.CreateAdRequest{
		Title:      "mountain bike",
		PriceCents: 15000,
		PhotoURL:   "https://example.com/bike.jpg",
		OwnerID:    "user-1",
	}

	t.Run("nominal", func(t *testing.T) {
		m := mock.New(t)
		m.On("CreateAd", ctx, daoReq).Return(domain.AdID(7), nil)

		createAd, err := usecase.NewCreateAdFunc(m, usecase.CreationQuota{Enabled: false})
		require.NoError(t, err)

		got, err := createAd(ctx, ucReq)

		require.NoError(t, err)
		assert.Equal(t, domain.AdID(7), got)
	})

	t.Run("error from dao", func(t *testing.T) {
		m := mock.New(t)
		dbErr := errors.New("connection reset")
		m.On("CreateAd", ctx, daoReq).Return(domain.AdID(0), dbErr)

		createAd, err := usecase.NewCreateAdFunc(m, usecase.CreationQuota{Enabled: false})
		require.NoError(t, err)

		_, err = createAd(ctx, ucReq)

		require.Error(t, err)
		assert.ErrorIs(t, err, dbErr)
	})

	t.Run("Create ad with quota feature enabled", func(t *testing.T) {
		ctx := context.Background()
		quota := usecase.CreationQuota{Enabled: true, Limit: 3, Window: 24 * time.Hour}
		owner := domain.UserID("user-1")
		ucReq := usecase.CreateAdRequest{Title: "mountain bike", PriceCents: 15000, PhotoURL: "https://example.com/bike.jpg", OwnerID: owner}
		daoReq := adsdao.CreateAdRequest{Title: "mountain bike", PriceCents: 15000, PhotoURL: "https://example.com/bike.jpg", OwnerID: owner}

		since := testifymock.MatchedBy(func(since time.Time) bool {
			return time.Since(since).Round(time.Minute) == quota.Window
		})

		t0 := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
		// ads returns n creation times, most recent first, one hour apart.
		ads := func(n int) []time.Time {
			times := make([]time.Time, n)
			for i := range times {
				times[i] = t0.Add(-time.Duration(i) * time.Hour)
			}

			return times
		}

		newCreateAd := func(t *testing.T, m *mock.Mock) usecase.CreateAdFunc {
			t.Helper()
			createAd, err := usecase.NewCreateAdFunc(m, quota)
			require.NoError(t, err)

			return createAd
		}

		t.Run("creates the ad under the quota", func(t *testing.T) {
			m := mock.New(t)
			m.On("Begin", ctx).Return(nil).Once()
			lock := m.On("LockOwner", ctx, owner).Return(nil).Once()
			list := m.On("ListAdsTimes", ctx, owner, since, quota.Limit).Return(ads(2), nil).Once().NotBefore(lock)
			m.On("CreateAd", ctx, daoReq).Return(domain.AdID(7), nil).Once().NotBefore(list)
			m.On("Commit").Return(nil).Once()
			m.On("Rollback").Return(nil).Once()

			got, err := newCreateAd(t, m)(ctx, ucReq)

			require.NoError(t, err)
			assert.Equal(t, domain.AdID(7), got)
		})

		t.Run("refuses once the quota is reached", func(t *testing.T) {
			m := mock.New(t)
			m.On("Begin", ctx).Return(nil).Once()
			m.On("LockOwner", ctx, owner).Return(nil).Once()
			m.On("ListAdsTimes", ctx, owner, since, quota.Limit).Return(ads(3), nil).Once()
			m.On("Rollback").Return(nil).Once()

			_, err := newCreateAd(t, m)(ctx, ucReq)

			var quotaErr usecase.QuotaExceededError
			require.ErrorAs(t, err, &quotaErr)
			assert.Equal(t, t0.Add(-2*time.Hour).Add(quota.Window), quotaErr.RetryAt, "the oldest of the 3 counted ads leaves the window first")
		})

		t.Run("returns the error when the lock fails", func(t *testing.T) {
			m := mock.New(t)
			boom := errors.New("connection reset")
			m.On("Begin", ctx).Return(nil).Once()
			m.On("LockOwner", ctx, owner).Return(boom).Once()
			m.On("Rollback").Return(nil).Once()

			_, err := newCreateAd(t, m)(ctx, ucReq)

			assert.ErrorIs(t, err, boom)
		})

		t.Run("returns the error when the count fails", func(t *testing.T) {
			m := mock.New(t)
			boom := errors.New("connection reset")
			m.On("Begin", ctx).Return(nil).Once()
			m.On("LockOwner", ctx, owner).Return(nil).Once()
			m.On("ListAdsTimes", ctx, owner, since, quota.Limit).Return(nil, boom).Once()
			m.On("Rollback").Return(nil).Once()

			_, err := newCreateAd(t, m)(ctx, ucReq)

			assert.ErrorIs(t, err, boom)
		})
	})
}

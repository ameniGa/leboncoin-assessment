package usecase_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	testifymock "github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao/mock"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
)

func TestCreateAdValidation(t *testing.T) {
	ctx := context.Background()
	valid := usecase.CreateAdRequest{Title: "mountain bike", PriceCents: 15000, PhotoURL: "https://example.com/bike.jpg", OwnerID: "user-1"}

	for _, tc := range []struct {
		name   string
		change func(r *usecase.CreateAdRequest)
		want   []usecase.FieldError
	}{
		{"empty title", func(r *usecase.CreateAdRequest) { r.Title = "" }, []usecase.FieldError{{Field: "title", Message: "must not be empty"}}},
		{"blank title", func(r *usecase.CreateAdRequest) { r.Title = "   " }, []usecase.FieldError{{Field: "title", Message: "must not be empty"}}},
		{"title too long", func(r *usecase.CreateAdRequest) { r.Title = strings.Repeat("é", 101) }, []usecase.FieldError{{Field: "title", Message: "must be at most 100 characters"}}},
		{"negative price", func(r *usecase.CreateAdRequest) { r.PriceCents = -1 }, []usecase.FieldError{{Field: "price_cents", Message: "must not be negative"}}},
		{"empty photo URL", func(r *usecase.CreateAdRequest) { r.PhotoURL = "" }, []usecase.FieldError{{Field: "photo_url", Message: "must not be empty"}}},
		{"http photo URL", func(r *usecase.CreateAdRequest) { r.PhotoURL = "http://example.com/bike.jpg" }, []usecase.FieldError{{Field: "photo_url", Message: "must be an absolute https URL"}}},
		{"relative photo URL", func(r *usecase.CreateAdRequest) { r.PhotoURL = "/bike.jpg" }, []usecase.FieldError{{Field: "photo_url", Message: "must be an absolute https URL"}}},
		{"photo URL too long", func(r *usecase.CreateAdRequest) { r.PhotoURL = "https://example.com/" + strings.Repeat("a", 2048) }, []usecase.FieldError{{Field: "photo_url", Message: "must be at most 2048 characters"}}},
		{"every field invalid", func(r *usecase.CreateAdRequest) { *r = usecase.CreateAdRequest{PriceCents: -1, OwnerID: "user-1"} }, []usecase.FieldError{
			{Field: "title", Message: "must not be empty"},
			{Field: "price_cents", Message: "must not be negative"},
			{Field: "photo_url", Message: "must not be empty"},
		}},
	} {
		t.Run("rejects "+tc.name+" without calling the dao", func(t *testing.T) {
			m := mock.New(t) // no expectation: any dao call fails the test
			createAd, err := usecase.NewCreateAdFunc(m, usecase.CreationQuota{Enabled: true, Limit: 5, Window: 24 * time.Hour})
			require.NoError(t, err)
			req := valid
			tc.change(&req)

			_, err = createAd(ctx, req)

			require.ErrorIs(t, err, usecase.ErrInvalidInput)
			invalid, ok := errors.AsType[usecase.InvalidInputError](err)
			require.True(t, ok)
			assert.Equal(t, tc.want, invalid.Fields)
		})
	}

	t.Run("accepts a free item, at price 0", func(t *testing.T) {
		m := mock.New(t)
		m.On("CreateAd", ctx, testifymock.Anything).Return(domain.AdID(1), nil).Once()
		createAd, err := usecase.NewCreateAdFunc(m, usecase.CreationQuota{Enabled: false})
		require.NoError(t, err)
		req := valid
		req.PriceCents = 0

		_, err = createAd(ctx, req)

		require.NoError(t, err)
	})
}

func TestImportAdsValidation(t *testing.T) {
	ctx := context.Background()
	bike := usecase.ImportedAd{Title: "bike", PriceCents: 5000, PhotoURL: "https://example.com/bike.jpg"}

	t.Run("rejects an empty import", func(t *testing.T) {
		_, err := usecase.NewImportAdsFunc(mock.New(t))(ctx, usecase.ImportAdsRequest{OwnerID: "user-1", IdempotencyKey: "key-1"})

		invalid, ok := errors.AsType[usecase.InvalidInputError](err)
		require.True(t, ok)
		assert.Equal(t, []usecase.FieldError{{Field: "ads", Message: "must contain at least one ad"}}, invalid.Fields)
	})

	t.Run("lists every invalid ad by position, and creates none", func(t *testing.T) {
		ads := []usecase.ImportedAd{bike, {Title: "", PriceCents: 100, PhotoURL: "https://example.com/a.jpg"}, bike, {Title: "car", PriceCents: -5, PhotoURL: "ftp://example.com/c.jpg"}}

		_, err := usecase.NewImportAdsFunc(mock.New(t))(ctx, usecase.ImportAdsRequest{OwnerID: "user-1", IdempotencyKey: "key-1", Ads: ads})

		require.ErrorIs(t, err, usecase.ErrInvalidInput)
		invalid, ok := errors.AsType[usecase.InvalidInputError](err)
		require.True(t, ok)
		assert.Equal(t, []usecase.FieldError{
			{Field: "ads[1].title", Message: "must not be empty"},
			{Field: "ads[3].price_cents", Message: "must not be negative"},
			{Field: "ads[3].photo_url", Message: "must be an absolute https URL"},
		}, invalid.Fields)
	})
}

func TestInvalidInputErrorMessage(t *testing.T) {
	err := usecase.InvalidInputError{Fields: []usecase.FieldError{{Field: "title", Message: "must not be empty"}, {Field: "price_cents", Message: "must not be negative"}}}

	assert.Equal(t, "invalid input: title must not be empty, price_cents must not be negative", err.Error())
}

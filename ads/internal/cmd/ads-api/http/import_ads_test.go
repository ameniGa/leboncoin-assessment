package http

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/middleware"
)

func newImportAdsServer(fn usecase.ImportAdsFunc) *httptest.Server {
	mux := http.NewServeMux()
	mux.Handle("POST /ads/import", middleware.RequireAuth(handlerImportAds(fn)))
	return httptest.NewServer(mux)
}

func postImport(t *testing.T, url string, body importAdsBody, userID, idempotencyKey string) *http.Response {
	t.Helper()
	b, err := json.Marshal(body)
	require.NoError(t, err)

	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(b))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	if userID != "" {
		req.Header.Set("Authorization", userID)
	}
	if idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", idempotencyKey)
	}

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	return resp
}

func unexpectedImport(t *testing.T) usecase.ImportAdsFunc {
	return func(context.Context, usecase.ImportAdsRequest) ([]domain.AdID, error) {
		t.Fatal("usecase should not be called")
		return nil, nil
	}
}

func TestHandlerImportAds(t *testing.T) {
	body := importAdsBody{Ads: []createAdBody{
		{Title: "bike", PriceCents: 5000, PhotoURL: "https://example.com/bike.jpg"},
		{Title: "car", PriceCents: 200000, PhotoURL: "https://example.com/car.jpg"},
	}}

	t.Run("returns 201 with all generated IDs on success", func(t *testing.T) {
		var received usecase.ImportAdsRequest
		srv := newImportAdsServer(func(_ context.Context, req usecase.ImportAdsRequest) ([]domain.AdID, error) {
			received = req
			return []domain.AdID{10, 11}, nil
		})
		defer srv.Close()

		resp := postImport(t, srv.URL+"/ads/import", body, "user-42", "key-1")
		defer resp.Body.Close()

		assert.Equal(t, http.StatusCreated, resp.StatusCode)

		var got importAdsResponse
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&got))
		assert.Equal(t, []int64{10, 11}, got.IDs)

		assert.Equal(t, usecase.ImportAdsRequest{
			OwnerID:        "user-42",
			IdempotencyKey: "key-1",
			Ads: []usecase.ImportedAd{
				{Title: "bike", PriceCents: 5000, PhotoURL: "https://example.com/bike.jpg"},
				{Title: "car", PriceCents: 200000, PhotoURL: "https://example.com/car.jpg"},
			},
		}, received)
	})

	t.Run("bounds the usecase with a deadline", func(t *testing.T) {
		srv := newImportAdsServer(func(ctx context.Context, _ usecase.ImportAdsRequest) ([]domain.AdID, error) {
			_, ok := ctx.Deadline()
			assert.True(t, ok)
			return []domain.AdID{1}, nil
		})
		defer srv.Close()

		resp := postImport(t, srv.URL+"/ads/import", body, "user-1", "key-1")
		defer resp.Body.Close()

		assert.Equal(t, http.StatusCreated, resp.StatusCode)
	})

	t.Run("returns 500 on usecase error", func(t *testing.T) {
		srv := newImportAdsServer(func(context.Context, usecase.ImportAdsRequest) ([]domain.AdID, error) {
			return nil, errors.New("db down")
		})
		defer srv.Close()

		resp := postImport(t, srv.URL+"/ads/import", body, "user-1", "key-1")
		defer resp.Body.Close()

		assert.Equal(t, http.StatusInternalServerError, resp.StatusCode)
	})

	t.Run("still imports without an Idempotency-Key header, with a warning", func(t *testing.T) {
		var received usecase.ImportAdsRequest
		srv := newImportAdsServer(func(_ context.Context, req usecase.ImportAdsRequest) ([]domain.AdID, error) {
			received = req
			return []domain.AdID{10, 11}, nil
		})
		defer srv.Close()

		resp := postImport(t, srv.URL+"/ads/import", body, "user-1", "")
		defer resp.Body.Close()

		assert.Equal(t, http.StatusCreated, resp.StatusCode)
		assert.Contains(t, resp.Header.Get("Warning"), "Idempotency-Key")
		assert.Empty(t, received.IdempotencyKey)
	})

	t.Run("sends no warning when the Idempotency-Key header is set", func(t *testing.T) {
		srv := newImportAdsServer(func(context.Context, usecase.ImportAdsRequest) ([]domain.AdID, error) {
			return []domain.AdID{10, 11}, nil
		})
		defer srv.Close()

		resp := postImport(t, srv.URL+"/ads/import", body, "user-1", "key-1")
		defer resp.Body.Close()

		assert.Empty(t, resp.Header.Get("Warning"))
	})

	t.Run("returns 400 when the input in invalid", func(t *testing.T) {
		srv := newImportAdsServer(func(_ context.Context, _ usecase.ImportAdsRequest) ([]domain.AdID, error) {
			return nil, fmt.Errorf("unable to import ads: %w", usecase.InvalidInputError{Fields: []usecase.FieldError{
				{Field: "ads[1].title", Message: "must not be empty"},
				{Field: "ads[3].price_cents", Message: "must not be negative"},
			}})
		})
		defer srv.Close()

		resp := postImport(t, srv.URL+"/ads/import", body, "user-1", "key-1")
		defer resp.Body.Close()

		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	})

	t.Run("returns 400 when there are too many ads", func(t *testing.T) {
		srv := newImportAdsServer(unexpectedImport(t))
		defer srv.Close()

		resp := postImport(t, srv.URL+"/ads/import", importAdsBody{Ads: make([]createAdBody, importedAdsBatchSize+1)}, "user-1", "key-1")
		defer resp.Body.Close()

		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	})

	t.Run("returns 401 when Authorization header is missing", func(t *testing.T) {
		srv := newImportAdsServer(unexpectedImport(t))
		defer srv.Close()

		resp := postImport(t, srv.URL+"/ads/import", body, "", "key-1")
		defer resp.Body.Close()

		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	})

	t.Run("returns 400 on invalid body", func(t *testing.T) {
		srv := newImportAdsServer(unexpectedImport(t))
		defer srv.Close()

		req, err := http.NewRequest(http.MethodPost, srv.URL+"/ads/import", nil)
		require.NoError(t, err)
		req.Header.Set("Authorization", "user-1")

		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	})
}

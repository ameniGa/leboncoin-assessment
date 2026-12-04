package http

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/middleware"
)

const (
	importedAdsBatchSize = 100
	importTimeout        = 10 * time.Second
	headerIdempotencyKey = "Idempotency-Key"
)

type importAdsBody struct {
	Ads []createAdBody `json:"ads"`
}

type importAdsResponse struct {
	IDs []int64 `json:"ids"`
}

// handlerImportAds serves POST /ads/import.
func handlerImportAds(importAds usecase.ImportAdsFunc) http.HandlerFunc {
	return func(rw http.ResponseWriter, r *http.Request) {
		idempotencyKey := strings.TrimSpace(r.Header.Get(headerIdempotencyKey))
		if idempotencyKey == "" {
			slog.WarnContext(r.Context(), "bulk import without Idempotency-Key", "user_id", middleware.UserIDFromRequest(r))
			rw.Header().Set("Warning", `299 - "send an Idempotency-Key header to make retries safe"`)
		}

		var body importAdsBody
		if err := decodeBody(r, &body); err != nil {
			rw.WriteHeader(http.StatusBadRequest)
			return
		}

		if len(body.Ads) > importedAdsBatchSize {
			http.Error(rw, fmt.Sprintf("at most %d ads can be imported at once", importedAdsBatchSize), http.StatusBadRequest)
			return
		}

		ads := make([]usecase.ImportedAd, len(body.Ads))
		for i, ad := range body.Ads {
			ads[i] = usecase.ImportedAd{Title: ad.Title, PriceCents: ad.PriceCents, PhotoURL: ad.PhotoURL}
		}

		ctx, cancel := context.WithTimeout(r.Context(), importTimeout)
		defer cancel()

		adIDs, err := importAds(ctx, usecase.ImportAdsRequest{
			OwnerID:        middleware.UserIDFromRequest(r),
			IdempotencyKey: idempotencyKey,
			Ads:            ads,
		})
		if err != nil {
			if inputError, ok := errors.AsType[usecase.InvalidInputError](err); ok {
				writeInvalidInput(rw, inputError)
				return
			}

			rw.WriteHeader(http.StatusInternalServerError)
			return
		}

		ids := make([]int64, len(adIDs))
		for i, id := range adIDs {
			ids[i] = int64(id)
		}

		rw.Header().Set("Content-Type", "application/json")
		rw.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(rw).Encode(importAdsResponse{IDs: ids})
	}
}

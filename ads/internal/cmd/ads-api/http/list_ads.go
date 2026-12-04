package http

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
)

type listAdsItem struct {
	ID         int64     `json:"id"`
	Title      string    `json:"title"`
	PriceCents int64     `json:"price_cents"`
	PhotoURL   string    `json:"photo_url"`
	UserID     string    `json:"user_id"`
	CreatedAt  time.Time `json:"created_at"`
}

type listAdsResponse struct {
	Ads        []listAdsItem `json:"ads"`
	NextCursor *string       `json:"next_cursor"`
}

func adToListAdsItem(a domain.Ad) listAdsItem {
	return listAdsItem{
		ID:         int64(a.ID),
		Title:      a.Title,
		PriceCents: a.Price,
		PhotoURL:   a.PhotoURL,
		UserID:     a.UserID.String(),
		CreatedAt:  a.CreatedAt.UTC(),
	}
}

func handlerListAds(listAds usecase.ListAdsFunc) http.HandlerFunc {
	return func(rw http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()

		req := usecase.ListAdsRequest{
			Title: q.Get("title"),
			Limit: usecase.DefaultListLimit,
		}

		if raw := q.Get("limit"); raw != "" {
			v, err := strconv.Atoi(raw)
			if err != nil {
				writeInvalidInput(rw, usecase.InvalidInputError{Fields: []usecase.FieldError{{Field: "limit", Message: "must be an integer"}}})
				return
			}

			req.Limit = v
		}

		if raw := q.Get("cursor"); raw != "" {
			after, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || after <= 0 {
				writeInvalidInput(rw, usecase.InvalidInputError{Fields: []usecase.FieldError{{Field: "cursor", Message: "is invalid: send back the next_cursor of a previous page"}}})
				return
			}

			req.AfterID = domain.AdID(after)
		}

		if raw := q.Get("user_id"); raw != "" {
			ownerID := domain.UserID(raw)
			req.OwnerID = ownerID
		}

		if raw := q.Get("min_price_cents"); raw != "" {
			v, err := strconv.ParseInt(raw, 10, 64)
			if err != nil {
				rw.WriteHeader(http.StatusBadRequest)
				return
			}

			req.MinPriceCents = v
		}

		if raw := q.Get("max_price_cents"); raw != "" {
			v, err := strconv.ParseInt(raw, 10, 64)
			if err != nil {
				rw.WriteHeader(http.StatusBadRequest)
				return
			}

			req.MaxPriceCents = v
		}

		page, err := listAds(r.Context(), req)
		if err != nil {
			if invalid, ok := errors.AsType[usecase.InvalidInputError](err); ok {
				writeInvalidInput(rw, invalid)
				return
			}

			rw.WriteHeader(http.StatusInternalServerError)
			return
		}

		items := make([]listAdsItem, 0, len(page.Ads))
		for _, a := range page.Ads {
			items = append(items, adToListAdsItem(a))
		}

		resp := listAdsResponse{Ads: items}
		if page.NextAfterID != 0 {
			next := page.NextAfterID.String()
			resp.NextCursor = &next
		}

		rw.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(rw).Encode(resp)
	}
}

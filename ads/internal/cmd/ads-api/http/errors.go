package http

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
)

type errorResponse struct {
	Type   string       `json:"type"`
	Title  string       `json:"title"`
	Status int          `json:"status"`
	Errors []errorField `json:"errors,omitempty"`
}

type errorField struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

func writeErrorResponse(rw http.ResponseWriter, body errorResponse) {
	rw.Header().Set("Content-Type", "application/problem+json")
	rw.WriteHeader(body.Status)
	_ = json.NewEncoder(rw).Encode(body)
}

func writeInvalidInput(rw http.ResponseWriter, err usecase.InvalidInputError) {
	fields := make([]errorField, len(err.Fields))
	for i, f := range err.Fields {
		fields[i] = errorField{Field: f.Field, Message: f.Message}
	}

	writeErrorResponse(rw, errorResponse{
		Type:   "invalid_input",
		Title:  "The request contains invalid fields",
		Status: http.StatusBadRequest,
		Errors: fields,
	})
}

func writeInternalError(rw http.ResponseWriter, r *http.Request, err error) {
	slog.ErrorContext(r.Context(), "request failed", "method", r.Method, "path", r.URL.Path, "error", err)
	rw.WriteHeader(http.StatusInternalServerError)
}

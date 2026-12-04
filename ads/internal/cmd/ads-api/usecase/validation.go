package usecase

import (
	"fmt"
	"net/url"
	"strings"
	"unicode/utf8"
)

const (
	maxTitleLength    = 100
	maxPhotoURLLength = 2048
)

func validateAd(prefix, title string, priceCents int64, photoURL string) []FieldError {
	var fields []FieldError

	switch title = strings.TrimSpace(title); {
	case title == "":
		fields = append(fields, FieldError{Field: prefix + "title", Message: "must not be empty"})
	case utf8.RuneCountInString(title) > maxTitleLength:
		fields = append(fields, FieldError{Field: prefix + "title", Message: fmt.Sprintf("must be at most %d characters", maxTitleLength)})
	}

	if priceCents < 0 {
		fields = append(fields, FieldError{Field: prefix + "price_cents", Message: "must not be negative"})
	}

	if message := photoURLError(photoURL); message != "" {
		fields = append(fields, FieldError{Field: prefix + "photo_url", Message: message})
	}

	return fields
}

func photoURLError(raw string) string {
	if raw == "" {
		return "must not be empty"
	}

	if len(raw) > maxPhotoURLLength {
		return fmt.Sprintf("must be at most %d characters", maxPhotoURLLength)
	}

	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return "must be an absolute https URL"
	}

	return ""
}

func validateImport(ads []ImportedAd) []FieldError {
	if len(ads) == 0 {
		return []FieldError{{Field: "ads", Message: "must contain at least one ad"}}
	}

	var fields []FieldError
	for i, ad := range ads {
		fields = append(fields, validateAd(fmt.Sprintf("ads[%d].", i), ad.Title, ad.PriceCents, ad.PhotoURL)...)
	}

	return fields
}

func invalidInput(fields []FieldError) error {
	if len(fields) == 0 {
		return nil
	}

	return InvalidInputError{Fields: fields}
}

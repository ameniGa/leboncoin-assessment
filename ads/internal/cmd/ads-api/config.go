package main

import (
	"log/slog"
	"os"
	"strconv"
	"time"
)

// Config holds everything the API needs to start.
type Config struct {
	// HTTPAddr is the address the API listens on, for example ":8080".
	HTTPAddr string
	// DatabaseURL is the PostgreSQL connection string.
	DatabaseURL string
	// IdentityURL is the base URL of the identity service.
	IdentityURL string
	// IdentityTimeout bounds every call to the identity service.
	IdentityTimeout time.Duration
	// IdentityCacheSize is the maximum number of users kept in memory.
	IdentityCacheSize int
	// IdentityCacheTTL is how long a user is served from memory.
	IdentityCacheTTL time.Duration
	// IdentityCacheNotFoundTTL is how long an unknown user is remembered as unknown.
	IdentityCacheNotFoundTTL time.Duration
	// IdentityCacheRetryInterval is how long to wait before refreshing a user again after the identity service failed. The last known answer is served meanwhile.
	IdentityCacheRetryInterval time.Duration
	// AdsQuotaFeature is the feature flag of the quota on POST /ads, set with ADS_QUOTA_FEATURE=on|off. Off by default.
	AdsQuotaFeature bool
	// AdsQuotaLimit is how many ads a user can create through POST /ads per AdsQuotaWindow.
	AdsQuotaLimit int
	// AdsQuotaWindow is the rolling window of the ads creation quota.
	AdsQuotaWindow time.Duration
}

// Load reads the configuration from the environment.
func Load() Config {
	return Config{
		HTTPAddr:        text("HTTP_ADDR", ":8080"),
		DatabaseURL:     text("DATABASE_URL", "postgres://ads:ads@localhost:5432/ads?sslmode=disable"),
		IdentityURL:     text("IDENTITY_URL", "http://localhost:8081"),
		IdentityTimeout: duration("IDENTITY_TIMEOUT", 300*time.Millisecond),

		IdentityCacheSize:          integer("IDENTITY_CACHE_SIZE", 10_000),
		IdentityCacheTTL:           duration("IDENTITY_CACHE_TTL", 5*time.Minute),
		IdentityCacheNotFoundTTL:   duration("IDENTITY_CACHE_NOT_FOUND_TTL", time.Minute),
		IdentityCacheRetryInterval: duration("IDENTITY_CACHE_RETRY_INTERVAL", 10*time.Second),

		AdsQuotaFeature: feature("ADS_QUOTA_FEATURE", false),
		AdsQuotaLimit:   integer("ADS_QUOTA_LIMIT", 5),
		AdsQuotaWindow:  duration("ADS_QUOTA_WINDOW", 24*time.Hour),
	}
}

func text(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}

	return fallback
}

func duration(name string, fallback time.Duration) time.Duration {
	value, err := time.ParseDuration(os.Getenv(name))
	if err != nil {
		return fallback
	}

	return value
}

func integer(name string, fallback int) int {
	value, err := strconv.Atoi(os.Getenv(name))
	if err != nil {
		return fallback
	}

	return value
}

// feature reads a feature flag set to "on" or "off".
func feature(name string, fallback bool) bool {
	switch value := os.Getenv(name); value {
	case "on":
		return true
	case "off":
		return false
	case "":
		return fallback
	default:
		slog.Warn("invalid feature flag value, using the default", "name", name, "value", value, "default", fallback)

		return fallback
	}
}

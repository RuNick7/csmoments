// Package config reads runtime configuration from environment variables.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

type Role string

const (
	RoleAPI    Role = "api"
	RoleWorker Role = "worker"
	RoleAll    Role = "all"
)

type Config struct {
	ServerRole  Role
	HTTPAddr    string
	DatabaseURL string

	SessionCookieName   string
	SessionCookieSecure bool
	SessionTTL          time.Duration

	MaxDemoSizeBytes     int64
	MaxDemoCount         int64
	MaxTotalStorageBytes int64
	TempDir              string

	// StorageEndpoint is used for the backend's own Put/Delete/Head calls —
	// normally an internal address (e.g. the SeaweedFS container on the
	// docker network).
	StorageEndpoint string
	// StoragePresignEndpoint, if set, is used instead of StorageEndpoint only
	// for computing presigned URL signatures. It must match whatever Host
	// header a CDN in front of storage restores when forwarding to the
	// origin — sign against the wrong host and the origin's SigV4 check
	// fails. Falls back to StorageEndpoint when unset (plain Phase 1, no CDN).
	StoragePresignEndpoint string
	StorageRegion          string
	StorageBucket          string
	StorageAccessKey       string
	StorageSecretKey       string
	StorageUsePathStyle    bool
	StoragePublicBaseURL   string
}

func Load() (*Config, error) {
	cfg := &Config{
		ServerRole:        Role(getEnv("SERVER_ROLE", string(RoleAll))),
		HTTPAddr:          getEnv("HTTP_ADDR", ":8080"),
		DatabaseURL:       os.Getenv("DATABASE_URL"),
		SessionCookieName: getEnv("SESSION_COOKIE_NAME", "csmoments_session"),

		TempDir: getEnv("TEMP_DIR", filepath.Join(os.TempDir(), "csmoments-uploads")),

		StorageEndpoint:        os.Getenv("STORAGE_ENDPOINT"),
		StoragePresignEndpoint: os.Getenv("STORAGE_PRESIGN_ENDPOINT"),
		StorageRegion:          getEnv("STORAGE_REGION", "us-east-1"),
		StorageBucket:          getEnv("STORAGE_BUCKET", "csmoments-demos"),
		StorageAccessKey:       os.Getenv("STORAGE_ACCESS_KEY"),
		StorageSecretKey:       os.Getenv("STORAGE_SECRET_KEY"),
		StoragePublicBaseURL:   os.Getenv("STORAGE_PUBLIC_BASE_URL"),
	}

	if cfg.DatabaseURL == "" {
		return nil, fmt.Errorf("DATABASE_URL is required")
	}

	var err error
	if cfg.SessionTTL, err = getEnvDuration("SESSION_TTL", 30*24*time.Hour); err != nil {
		return nil, err
	}
	if cfg.MaxDemoSizeBytes, err = getEnvInt64("MAX_DEMO_SIZE_BYTES", 500*1024*1024); err != nil {
		return nil, err
	}
	if cfg.MaxDemoCount, err = getEnvInt64("MAX_DEMO_COUNT", 2000); err != nil {
		return nil, err
	}
	if cfg.MaxTotalStorageBytes, err = getEnvInt64("MAX_TOTAL_STORAGE_BYTES", 200*1024*1024*1024); err != nil {
		return nil, err
	}
	if cfg.StorageUsePathStyle, err = getEnvBool("STORAGE_USE_PATH_STYLE", true); err != nil {
		return nil, err
	}
	if cfg.SessionCookieSecure, err = getEnvBool("SESSION_COOKIE_SECURE", false); err != nil {
		return nil, err
	}

	switch cfg.ServerRole {
	case RoleAPI, RoleWorker, RoleAll:
	default:
		return nil, fmt.Errorf("invalid SERVER_ROLE %q: must be api, worker, or all", cfg.ServerRole)
	}

	return cfg, nil
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getEnvInt64(key string, fallback int64) (int64, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid %s: %w", key, err)
	}
	return n, nil
}

func getEnvDuration(key string, fallback time.Duration) (time.Duration, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return 0, fmt.Errorf("invalid %s: %w", key, err)
	}
	return d, nil
}

func getEnvBool(key string, fallback bool) (bool, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return false, fmt.Errorf("invalid %s: %w", key, err)
	}
	return b, nil
}

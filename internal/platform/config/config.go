package config

import (
	"os"
	"strconv"
	"time"
)

const (
	defaultHTTPAddress          = ":8080"
	defaultHTTPClientTimeout    = 5 * time.Second
	defaultTokenTTL             = 24 * time.Hour
	defaultClaimLeaseDuration   = 30 * time.Second
	defaultReaperInterval       = 5 * time.Second
	defaultDispatcherInterval   = 3 * time.Second
	defaultWorkerActivityWindow = 45 * time.Second
	defaultPasswordMinLength    = 10
	defaultTaskTitleMaxLength   = 120
	defaultTaskPayloadMaxLength = 2000
)

type Config struct {
	ServiceName          string
	HTTPAddress          string
	DatabaseURL          string
	JWTSecret            string
	ServiceSharedSecret  string
	TaskServiceURL       string
	WorkerServiceURL     string
	HTTPClientTimeout    time.Duration
	TokenTTL             time.Duration
	ClaimLeaseDuration   time.Duration
	ReaperInterval       time.Duration
	DispatcherInterval   time.Duration
	WorkerActivityWindow time.Duration
	PasswordMinLength    int
	TaskTitleMaxLength   int
	TaskPayloadMaxLength int
}

func Load() Config {
	return Config{
		ServiceName:          envOrDefault("SERVICE_NAME", "syncrowd"),
		HTTPAddress:          envOrDefault("HTTP_ADDR", defaultHTTPAddress),
		DatabaseURL:          os.Getenv("DATABASE_URL"),
		JWTSecret:            envOrDefault("JWT_SECRET", "syncrowd-development-secret"),
		ServiceSharedSecret:  envOrDefault("SERVICE_SHARED_SECRET", "syncrowd-internal-secret"),
		TaskServiceURL:       os.Getenv("TASK_SERVICE_URL"),
		WorkerServiceURL:     os.Getenv("WORKER_SERVICE_URL"),
		HTTPClientTimeout:    durationOrDefault("HTTP_CLIENT_TIMEOUT", defaultHTTPClientTimeout),
		TokenTTL:             durationOrDefault("TOKEN_TTL", defaultTokenTTL),
		ClaimLeaseDuration:   durationOrDefault("CLAIM_LEASE_DURATION", defaultClaimLeaseDuration),
		ReaperInterval:       durationOrDefault("REAPER_INTERVAL", defaultReaperInterval),
		DispatcherInterval:   durationOrDefault("DISPATCHER_INTERVAL", defaultDispatcherInterval),
		WorkerActivityWindow: durationOrDefault("WORKER_ACTIVITY_WINDOW", defaultWorkerActivityWindow),
		PasswordMinLength:    intOrDefault("PASSWORD_MIN_LENGTH", defaultPasswordMinLength),
		TaskTitleMaxLength:   intOrDefault("TASK_TITLE_MAX_LENGTH", defaultTaskTitleMaxLength),
		TaskPayloadMaxLength: intOrDefault("TASK_PAYLOAD_MAX_LENGTH", defaultTaskPayloadMaxLength),
	}
}

func envOrDefault(key string, fallback string) string {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	return value
}

func durationOrDefault(key string, fallback time.Duration) time.Duration {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := time.ParseDuration(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func intOrDefault(key string, fallback int) int {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}

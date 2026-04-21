package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/joho/godotenv"
)

const (
	defaultAddr             = ":3000"
	defaultAPIBaseURL       = "https://api.kronan.is"
	defaultRequestTimeout   = 15 * time.Second
	defaultGameTimezone     = "Atlantic/Reykjavik"
	defaultSyncSchedule     = "5 0 * * *"
	defaultCookieName       = "price_guesser_session"
	defaultDailyProductGoal = 3
)

type Config struct {
	Addr              string
	DatabaseURL       string
	KronanAPIBaseURL  string
	KronanAPIToken    string
	RequestTimeout    time.Duration
	GameTimezone      string
	SyncSchedule      string
	SessionCookieName string
	SessionCookiePath string
	SessionSecure     bool
	DailyProductGoal  int
}

func Load() (Config, error) {
	if err := loadDotEnv(); err != nil {
		return Config{}, err
	}

	cfg := Config{
		Addr:              getEnv("APP_ADDR", defaultAddr),
		DatabaseURL:       os.Getenv("DATABASE_URL"),
		KronanAPIBaseURL:  getEnv("KRONAN_API_BASE_URL", defaultAPIBaseURL),
		KronanAPIToken:    os.Getenv("KRONAN_API_TOKEN"),
		GameTimezone:      getEnv("GAME_TIMEZONE", defaultGameTimezone),
		SyncSchedule:      getEnv("GAME_SYNC_SCHEDULE", defaultSyncSchedule),
		SessionCookieName: getEnv("SESSION_COOKIE_NAME", defaultCookieName),
		SessionCookiePath: getEnv("SESSION_COOKIE_PATH", "/"),
		SessionSecure:     getEnvBool("SESSION_COOKIE_SECURE", false),
		DailyProductGoal:  getEnvInt("DAILY_PRODUCT_COUNT", defaultDailyProductGoal),
	}

	timeout, err := getEnvDuration("KRONAN_API_TIMEOUT", defaultRequestTimeout)
	if err != nil {
		return Config{}, fmt.Errorf("parse KRONAN_API_TIMEOUT: %w", err)
	}
	cfg.RequestTimeout = timeout

	switch {
	case cfg.DatabaseURL == "":
		return Config{}, errors.New("DATABASE_URL is required")
	case cfg.DailyProductGoal <= 0:
		return Config{}, errors.New("DAILY_PRODUCT_COUNT must be greater than 0")
	}

	if _, err := time.LoadLocation(cfg.GameTimezone); err != nil {
		return Config{}, fmt.Errorf("load GAME_TIMEZONE: %w", err)
	}

	return cfg, nil
}

func loadDotEnv() error {
	if _, err := os.Stat(".env"); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("stat .env: %w", err)
	}

	if err := godotenv.Load(".env"); err != nil {
		return fmt.Errorf("load .env: %w", err)
	}

	return nil
}

func getEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func getEnvBool(key string, fallback bool) bool {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}

	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return fallback
	}

	return parsed
}

func getEnvInt(key string, fallback int) int {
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

func getEnvDuration(key string, fallback time.Duration) (time.Duration, error) {
	value := os.Getenv(key)
	if value == "" {
		return fallback, nil
	}

	return time.ParseDuration(value)
}

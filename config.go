package main

import (
	"fmt"
	"log/slog"
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

// Config holds all application configuration loaded from environment variables.
type Config struct {
	TelegramToken         string
	TelegramOwnerID       int64
	TelegramWebhookURL    string
	TelegramWebhookSecret string
	Port                  string
	TmuxSessionName       string
	DebounceMs            int
	LogLevel              slog.Level
}

// LoadConfig reads .env file and returns a validated Config.
func LoadConfig() Config {
	_ = godotenv.Load()

	token := required("TELEGRAM_TOKEN")
	ownerIDStr := required("TELEGRAM_OWNER_ID")
	webhookURL := required("TELEGRAM_WEBHOOK_URL")

	ownerID, err := strconv.ParseInt(ownerIDStr, 10, 64)
	if err != nil {
		panic(fmt.Sprintf("TELEGRAM_OWNER_ID must be a number, got %q", ownerIDStr))
	}

	debounceMs, _ := strconv.Atoi(envOrDefault("CC_DEBOUNCE_MS", "3000"))

	return Config{
		TelegramToken:         token,
		TelegramOwnerID:       ownerID,
		TelegramWebhookURL:    webhookURL,
		TelegramWebhookSecret: envOrDefault("TELEGRAM_WEBHOOK_SECRET", ""),
		Port:                  envOrDefault("PORT", "8877"),
		TmuxSessionName:       envOrDefault("TMUX_SESSION_NAME", "cc"),
		DebounceMs:            debounceMs,
		LogLevel:              parseLogLevel(envOrDefault("LOG_LEVEL", "info")),
	}
}

func required(key string) string {
	val := os.Getenv(key)
	if val == "" {
		panic(fmt.Sprintf("Missing required env: %s", key))
	}
	return val
}

func envOrDefault(key, fallback string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return fallback
}

func parseLogLevel(s string) slog.Level {
	switch s {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

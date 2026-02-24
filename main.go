// Package main implements the tg-claude-bridge Telegram bot.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	// 1. Load config
	cfg := LoadConfig()

	// 2. Setup logger
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: cfg.LogLevel,
	})))

	// 3. Verify tmux session
	if err := ConnectSession(cfg.TmuxSessionName); err != nil {
		slog.Error("Failed to connect to tmux session", "err", err)
		os.Exit(1)
	}

	// 4. Start output listener
	listener := NewOutputListener(cfg.TmuxSessionName, 500, cfg.DebounceMs)
	listener.Start()

	// 5. Create bot
	bot, err := NewBot(cfg)
	if err != nil {
		slog.Error("Failed to create bot", "err", err)
		os.Exit(1)
	}

	// 6. Bind output listener to bot
	bot.BindOutputListener(listener)

	// 7. Setup HTTP server
	mux := http.NewServeMux()
	bot.RegisterWebhook(mux)

	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"status":    "ok",
			"timestamp": time.Now().UTC().Format(time.RFC3339),
		})
	})

	server := &http.Server{
		Addr:    fmt.Sprintf(":%s", cfg.Port),
		Handler: mux,
	}

	go func() {
		slog.Info("Server started", "port", cfg.Port)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("Server error", "err", err)
			os.Exit(1)
		}
	}()

	// 8. Set Telegram webhook
	bot.SetWebhook()

	// 9. Wait for shutdown signal
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGTERM, syscall.SIGINT)
	sig := <-quit

	slog.Info("Shutdown signal received", "signal", sig)

	// 10. Graceful shutdown
	listener.Stop()
	bot.DeleteWebhook()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		slog.Error("Server forced shutdown", "err", err)
	} else {
		slog.Info("HTTP server closed")
	}
}

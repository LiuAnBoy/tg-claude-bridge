package main

import (
	"fmt"
	"log/slog"
	"os/exec"
	"strings"
)

// tmuxExec runs a tmux command and returns trimmed stdout.
func tmuxExec(args string) (string, error) {
	out, err := exec.Command("tmux", strings.Fields(args)...).Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// ConnectSession verifies the tmux session exists.
// Does NOT create the session — it must be started via start-tmux.sh.
func ConnectSession(sessionName string) error {
	_, err := tmuxExec(fmt.Sprintf("has-session -t %s", sessionName))
	if err != nil {
		return fmt.Errorf("tmux session %q not found. Run start-tmux.sh first", sessionName)
	}
	slog.Info("Connected to tmux session", "sessionName", sessionName)
	return nil
}

// SendKeys sends text to the tmux pane via send-keys.
// Text and Enter are sent separately — CC interactive mode submits on Enter.
func SendKeys(sessionName, text string) error {
	escaped := strings.ReplaceAll(text, "'", "'\\''")

	cmd := exec.Command("tmux", "send-keys", "-t", sessionName, escaped)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("send-keys text: %w", err)
	}

	cmd = exec.Command("tmux", "send-keys", "-t", sessionName, "Enter")
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("send-keys Enter: %w", err)
	}

	slog.Info("Sent keys to tmux", "text", truncateStr(text, 80))
	return nil
}

func truncateStr(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}

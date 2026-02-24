package main

import (
	"fmt"
	"log/slog"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"
)

// UI noise patterns that should be filtered from CC output.
var uiNoisePatterns = []*regexp.Regexp{
	regexp.MustCompile(`^[─━]+$`),            // separator lines
	regexp.MustCompile(`⏵⏵`),                 // status bar
	regexp.MustCompile(`bypass permissions`), // permission toggle
	regexp.MustCompile(`shift\+tab`),         // UI hint
	regexp.MustCompile(`ctrl\+g`),            // UI hint
	regexp.MustCompile(`Esc to`),             // UI hint
	regexp.MustCompile(`^\s*✻\s*$`),          // logo
	regexp.MustCompile(`^\s*\|$`),            // logo
	regexp.MustCompile(`▟█▙`),                // logo
	regexp.MustCompile(`▐▛███▜▌`),            // logo
	regexp.MustCompile(`▜█████▛`),            // logo
	regexp.MustCompile(`▘▘\s*▝▝`),            // logo
	regexp.MustCompile(`Claude Code v`),      // version line
	regexp.MustCompile(`Try "`),              // hint text
	regexp.MustCompile(`^[✻✽✶✢✷·*⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏●]\s*.+…\s*$`),         // spinner/thinking lines
	regexp.MustCompile(`^\(\d+s · [↑↓] \d+ tokens · thought for`), // streaming status
}

var (
	bulletMarkerRe = regexp.MustCompile(`^\s*●`)
	bulletStripRe  = regexp.MustCompile(`^\s*●\s?`)
	continuationRe = regexp.MustCompile(`^  `)
	spinnerStripRe = regexp.MustCompile(`[✻✽✶✢✷·*⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏●]\s*\S+…`)
	inputLineRe    = regexp.MustCompile(`^❯.+`) // CC uses NBSP (U+00A0) after ❯
	emptyPromptRe  = regexp.MustCompile(`^❯[\s\x{00a0}]*$`)
)

// OutputListener polls tmux capture-pane to detect new CC response content.
// Tracks the latest response block and sends deltas via a channel.
type OutputListener struct {
	sessionName  string
	pollInterval time.Duration
	debounce     time.Duration
	outputCh     chan string

	sentLength   int
	lastResponse string
	pendingDelta string

	mu            sync.Mutex
	stopCh        chan struct{}
	timerMu       sync.Mutex
	debounceTimer *time.Timer

	// lastSentText tracks the most recent user message sent via SendKeys,
	// used to locate the input boundary in the pane when ❯ is missing.
	lastSentText string
	sentTextMu   sync.Mutex
}

// NewOutputListener creates a new OutputListener.
func NewOutputListener(sessionName string, pollIntervalMs, debounceMs int) *OutputListener {
	return &OutputListener{
		sessionName:  sessionName,
		pollInterval: time.Duration(pollIntervalMs) * time.Millisecond,
		debounce:     time.Duration(debounceMs) * time.Millisecond,
		outputCh:     make(chan string, 16),
		stopCh:       make(chan struct{}),
	}
}

// Output returns the channel that emits output deltas.
func (ol *OutputListener) Output() <-chan string {
	return ol.outputCh
}

// Start begins polling tmux capture-pane in a goroutine.
// Initializes baseline from current pane content to avoid re-emitting old output.
func (ol *OutputListener) Start() {
	// Snapshot current pane as baseline so existing content is not re-emitted
	pane := ol.capturePaneContent()
	if pane != "" {
		response := ol.extractLatestResponse(pane)
		ol.lastResponse = response
		ol.sentLength = len(response)
		slog.Debug("Output listener baseline initialized", "len", len(response))
	}

	slog.Info("Output listener started",
		"pollIntervalMs", ol.pollInterval.Milliseconds(),
		"debounceMs", ol.debounce.Milliseconds(),
	)

	go func() {
		ticker := time.NewTicker(ol.pollInterval)
		defer ticker.Stop()

		for {
			select {
			case <-ol.stopCh:
				return
			case <-ticker.C:
				ol.poll()
			}
		}
	}()
}

// Stop stops the poller and flushes any pending output.
func (ol *OutputListener) Stop() {
	close(ol.stopCh)

	ol.timerMu.Lock()
	if ol.debounceTimer != nil {
		ol.debounceTimer.Stop()
	}
	ol.timerMu.Unlock()

	ol.flush()
	slog.Info("Output listener stopped")
}

// SetLastInput records the most recent user message text for input boundary detection.
func (ol *OutputListener) SetLastInput(text string) {
	ol.sentTextMu.Lock()
	defer ol.sentTextMu.Unlock()
	ol.lastSentText = text
}

// capturePaneContent runs tmux capture-pane and returns the output.
func (ol *OutputListener) capturePaneContent() string {
	cmd := exec.Command("tmux", "capture-pane", "-t", ol.sessionName, "-p", "-S", "-500")
	out, err := cmd.Output()
	if err != nil {
		slog.Error("Failed to capture pane", "err", err)
		return ""
	}
	return string(out)
}

// extractLatestResponse finds the last user input line and returns
// everything after it, filtered for UI noise.
// Checks both "❯ <input>" prompt lines and lastSentText as fallback
// (CC TUI sometimes renders submitted input without ❯ prefix).
func (ol *OutputListener) extractLatestResponse(paneContent string) string {
	lines := strings.Split(paneContent, "\n")

	// Get lastSentText for fallback matching
	ol.sentTextMu.Lock()
	sentText := ol.lastSentText
	ol.sentTextMu.Unlock()

	// Find the last user input line (scan from bottom)
	lastInputIdx := -1
	for i := len(lines) - 1; i >= 0; i-- {
		trimmed := strings.TrimSpace(lines[i])
		// Match ❯ <input> pattern
		if inputLineRe.MatchString(trimmed) {
			lastInputIdx = i
			break
		}
		// Fallback: match exact sent text (CC may render without ❯ prefix)
		if sentText != "" && trimmed == sentText {
			lastInputIdx = i
			break
		}
	}

	if lastInputIdx < 0 {
		return ""
	}

	slog.Debug("extractLatestResponse",
		"lastInputIdx", lastInputIdx,
		"totalLines", len(lines),
		"inputLine", strings.TrimSpace(lines[lastInputIdx]),
	)

	responseLines := lines[lastInputIdx+1:]
	var result []string

	for _, line := range responseLines {
		// Strip ● marker or continuation indent
		var stripped string
		if bulletMarkerRe.MatchString(line) {
			stripped = bulletStripRe.ReplaceAllString(line, "")
		} else {
			stripped = continuationRe.ReplaceAllString(line, "")
		}

		// Strip inline spinner patterns
		stripped = spinnerStripRe.ReplaceAllString(stripped, "")

		// Filter UI noise
		trimmed := strings.TrimSpace(stripped)
		if trimmed == "" {
			result = append(result, stripped)
			continue
		}
		if emptyPromptRe.MatchString(trimmed) || inputLineRe.MatchString(trimmed) {
			continue
		}

		isNoise := false
		for _, p := range uiNoisePatterns {
			if p.MatchString(trimmed) {
				isNoise = true
				break
			}
		}
		if !isNoise {
			result = append(result, stripped)
		}
	}

	return strings.TrimSpace(strings.Join(result, "\n"))
}

// poll captures the pane and detects new response content.
func (ol *OutputListener) poll() {
	pane := ol.capturePaneContent()
	if pane == "" {
		return
	}

	response := ol.extractLatestResponse(pane)

	ol.mu.Lock()
	defer ol.mu.Unlock()

	// New user input — response block changed, reset tracking
	if len(response) < ol.sentLength {
		ol.sentLength = 0
		ol.lastResponse = ""
		ol.pendingDelta = ""
	}

	// No change
	if response == ol.lastResponse {
		return
	}

	ol.lastResponse = response

	// New content beyond what we've already sent
	if len(response) > ol.sentLength {
		delta := response[ol.sentLength:]
		ol.pendingDelta += delta
		ol.resetDebounce()
	}
}

// resetDebounce resets the debounce timer.
func (ol *OutputListener) resetDebounce() {
	ol.timerMu.Lock()
	defer ol.timerMu.Unlock()

	if ol.debounceTimer != nil {
		ol.debounceTimer.Stop()
	}
	ol.debounceTimer = time.AfterFunc(ol.debounce, func() {
		ol.mu.Lock()
		defer ol.mu.Unlock()
		ol.flushLocked()
	})
}

// flush acquires lock and flushes pending delta.
func (ol *OutputListener) flush() {
	ol.mu.Lock()
	defer ol.mu.Unlock()
	ol.flushLocked()
}

// flushLocked flushes pending delta (caller must hold ol.mu).
func (ol *OutputListener) flushLocked() {
	if ol.pendingDelta == "" {
		return
	}

	text := strings.TrimSpace(ol.pendingDelta)
	ol.pendingDelta = ""
	ol.sentLength = len(ol.lastResponse)

	if text != "" {
		slog.Debug("Emitting output delta", "len", len(text))
		select {
		case ol.outputCh <- text:
		default:
			slog.Warn("Output channel full, dropping delta", "len", len(text))
		}
	}
}

// CapturePaneContent is exported for testing. Returns the formatted capture-pane output.
func (ol *OutputListener) CapturePaneContent() string {
	return fmt.Sprintf("capture-pane -t %s -p -S -500", ol.sessionName)
}

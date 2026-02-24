#!/bin/sh
set -e

export PATH="/usr/local/go/bin:$HOME/go/bin:$PATH"

PROJECT_DIR="$(cd "$(dirname "$0")" && pwd)"
LOG_FILE="/tmp/tg-claude-bridge.log"
PID_FILE="/tmp/tg-claude-bridge.pid"
BINARY="$PROJECT_DIR/tg-claude-bridge"

# Check if already running
if [ -f "$PID_FILE" ] && kill -0 "$(cat "$PID_FILE")" 2>/dev/null; then
  echo "Bot is already running (PID: $(cat "$PID_FILE"))"
  exit 1
fi

# Ensure tmux session is running
SESSION_NAME="${TMUX_SESSION_NAME:-cc}"
if ! tmux has-session -t "$SESSION_NAME" 2>/dev/null; then
  echo "tmux session '$SESSION_NAME' not found, starting..."
  sh "$PROJECT_DIR/start-tmux.sh"
fi

# Build
echo "Building..."
cd "$PROJECT_DIR"
go build -o "$BINARY" .

# Clean up port
fuser -k 8877/tcp 2>/dev/null || true
sleep 1

# Start
nohup "$BINARY" > "$LOG_FILE" 2>&1 &
echo $! > "$PID_FILE"

echo "Bot started (PID: $!)"
echo "Log: $LOG_FILE"

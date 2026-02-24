#!/bin/sh

PID_FILE="/tmp/tg-claude-bridge.pid"

if [ ! -f "$PID_FILE" ]; then
  echo "PID file not found, trying to find process..."
  PID=$(pgrep -f "tg-claude-bridge" 2>/dev/null)
  if [ -z "$PID" ]; then
    echo "Bot is not running"
    exit 0
  fi
else
  PID=$(cat "$PID_FILE")
fi

if kill -0 "$PID" 2>/dev/null; then
  echo "Stopping bot (PID: $PID)..."
  kill "$PID"
  # Wait up to 5 seconds for graceful shutdown
  i=0
  while [ $i -lt 5 ]; do
    kill -0 "$PID" 2>/dev/null || break
    sleep 1
    i=$((i + 1))
  done
  # Force kill if still running
  if kill -0 "$PID" 2>/dev/null; then
    echo "Force killing..."
    kill -9 "$PID" 2>/dev/null
  fi
  echo "Bot stopped"
else
  echo "Bot is not running"
fi

rm -f "$PID_FILE"

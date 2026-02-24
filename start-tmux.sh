#!/bin/sh
# Starts the persistent tmux session with Claude Code on the host.
#
# Usage: sh start-tmux.sh

set -e

SESSION_NAME="${TMUX_SESSION_NAME:-cc}"
CC_COMMAND="${CC_COMMAND:-claude --dangerously-skip-permissions}"

if tmux has-session -t "$SESSION_NAME" 2>/dev/null; then
  echo "tmux session '$SESSION_NAME' already exists."
else
  echo "Creating tmux session '$SESSION_NAME' in $HOME..."
  tmux new-session -d -s "$SESSION_NAME" -x 200 -y 50 -c "$HOME"
  # Unset CLAUDECODE env var to avoid nested session detection
  tmux send-keys -t "$SESSION_NAME" "unset CLAUDECODE && $CC_COMMAND" Enter
  echo "Claude Code started in tmux session '$SESSION_NAME'."
fi

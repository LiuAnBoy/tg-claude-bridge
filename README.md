# tg-claude-bridge

A Telegram Bot that bridges messages to a persistent [Claude Code](https://docs.anthropic.com/en/docs/claude-code) (CC) interactive session running in tmux. Single binary, zero runtime dependencies beyond tmux.

## Architecture

```
Telegram App ──webhook──▶ HTTP Server ──send-keys──▶ tmux session (CC interactive)
     ▲                         │                                │
     │                    capture-pane polling (0.5s)            │
     └──── Telegram Bot API ◀──┘                                │
                               ◀────────────────────────────────┘
```

**How it works:**

1. You send a message in Telegram
2. The bot receives it via webhook and forwards it to CC using `tmux send-keys`
3. A polling loop captures the tmux pane content every 500ms
4. New response content is detected, filtered for UI noise, and formatted as Telegram HTML
5. After CC stops typing (3s debounce), the response is sent back to you

## Features

- **Single Binary** — Download and run, no runtime dependencies
- **Persistent CC Session** — CC runs continuously in tmux; maintains full conversation context
- **Real-time Streaming** — Responses streamed back to Telegram as CC types (debounced)
- **Full Agent Mode** — CC runs with `--dangerously-skip-permissions` for unrestricted access
- **Rich Formatting** — Markdown code blocks, bold, italic, lists converted to Telegram HTML
- **Box-drawing Table Support** — Automatically parses and formats ASCII tables
- **Code Block Detection** — Auto-detects code blocks even without markdown fences
- **Owner Whitelist** — Only the configured Telegram user can interact with the bot
- **UI Noise Filtering** — Strips CC's TUI elements (spinners, separators, logo, status bar)
- **Webhook Mode** — Uses Telegram webhooks for efficient resource usage
- **Graceful Shutdown** — Cleans up webhook and HTTP server; tmux session stays running
- **Message Splitting** — Long responses are split at paragraph boundaries to respect Telegram's 4096-char limit

## Prerequisites

- **tmux** installed
- **Claude Code** CLI installed and authenticated
- A **Telegram Bot** token (from [@BotFather](https://t.me/BotFather))
- A **public HTTPS endpoint** for webhooks (e.g., Cloudflare Tunnel, ngrok)

## Quick Start

### Option A: Download Binary (Recommended)

```sh
# Download latest release for your platform
# https://github.com/LiuAnBoy/tg-claude-bridge/releases

# Configure
cp .env.example .env
# Edit .env with your values

# Start
sh start.sh
```

### Option B: Build from Source

```sh
git clone https://github.com/LiuAnBoy/tg-claude-bridge.git
cd tg-claude-bridge
cp .env.example .env
# Edit .env with your values

# Build and start (automatically starts tmux + CC if needed)
sh start.sh
```

## Configuration

### Environment Variables

| Variable | Required | Default | Description |
|---|---|---|---|
| `TELEGRAM_TOKEN` | Yes | — | Bot token from [@BotFather](https://t.me/BotFather) |
| `TELEGRAM_OWNER_ID` | Yes | — | Your Telegram user ID (integer) |
| `TELEGRAM_WEBHOOK_URL` | Yes | — | Public HTTPS base URL (e.g., `https://tg-bot.example.com`) |
| `TELEGRAM_WEBHOOK_SECRET` | No | `""` | Random string appended to webhook path for security |
| `PORT` | No | `8877` | HTTP server listening port |
| `TMUX_SESSION_NAME` | No | `cc` | Name of the tmux session running CC |
| `CC_DEBOUNCE_MS` | No | `3000` | Milliseconds to wait after CC stops typing before sending output |
| `LOG_LEVEL` | No | `info` | Log verbosity: `debug`, `info`, `warn`, `error` |

### Finding Your Telegram User ID

Send a message to [@userinfobot](https://t.me/userinfobot) on Telegram.

### Webhook Setup

The bot registers a webhook at: `{TELEGRAM_WEBHOOK_URL}/webhook/{TELEGRAM_WEBHOOK_SECRET}`

Telegram sends updates to this URL. You need a publicly accessible HTTPS endpoint that forwards to the bot's HTTP server.

**Using Cloudflare Tunnel:**

```sh
# Add to ~/.cloudflared/config.yml:
# - hostname: tg-bot.example.com
#   service: http://localhost:8877
cloudflared tunnel route dns <tunnel-name> tg-bot.example.com
sudo systemctl restart cloudflared
```

**Using ngrok:**

```sh
ngrok http 8877
# Use the https URL as TELEGRAM_WEBHOOK_URL
```

## Usage

### Start / Stop

```sh
sh start.sh    # Build + auto-start tmux + run in background
sh stop.sh     # Graceful stop (tmux session stays running)
```

`start.sh` handles everything:
1. Checks if the bot is already running
2. Creates the tmux session with CC if it doesn't exist
3. Builds the binary
4. Starts the bot in the background
5. Logs to `/tmp/tg-claude-bridge.log`

`stop.sh` sends SIGTERM for graceful shutdown (webhook cleanup, listener flush), with a 5-second timeout before SIGKILL.

### tmux Session Management

The tmux session is created by `start-tmux.sh` and runs independently of the bot. Stopping the bot does **not** stop CC.

```sh
# Manually start tmux session
sh start-tmux.sh

# Attach to CC session (for debugging)
tmux attach -t cc

# Detach: press Ctrl+B then D
```

The tmux session runs CC with `--dangerously-skip-permissions` and unsets the `CLAUDECODE` env var to avoid nested session detection.

### Telegram Commands

| Command | Description |
|---|---|
| *(just type)* | Send message to Claude Code |
| `/help` | Show available commands |

Simply type any message in the Telegram chat with the bot, and it will be forwarded to CC. Responses are automatically sent back as they complete.

## Output Formatting

The bot converts CC's terminal output to Telegram-compatible HTML through a multi-stage pipeline:

### Pipeline

```
CC terminal output
    │
    ▼
extractLatestResponse()     Strip ● markers, 2-space indent, UI noise, spinners
    │
    ▼
extractBoxTables()          Parse box-drawing tables → <code> HTML rows
    │
    ▼
preprocessMarkdown()        Detect code blocks, add ``` fences
    │
    ▼
markdownToHTML()            Goldmark (GFM) → HTML
    │
    ▼
toTelegramHTML()            Convert to Telegram-safe HTML tags
    │
    ▼
splitTelegramMessages()     Split at paragraph boundaries (4096 char limit)
```

### Supported Formatting

| Element | Telegram HTML |
|---|---|
| `# Heading` | `<b>Heading</b>` |
| `**bold**` | `<b>bold</b>` |
| `*italic*` | `<i>italic</i>` |
| `` `code` `` | `<code>code</code>` |
| Code blocks | `<pre><code>...</code></pre>` |
| Lists | `- item` |
| Links | `<a href="...">text</a>` |
| Box-drawing tables | Parsed into aligned `<code>` rows |

### Code Block Detection

The formatter auto-detects code blocks even when CC outputs them without markdown fences:

1. **Language label** — A line that is exactly a language name (e.g., `python`) followed by code
2. **Unlabeled code blocks** — Lines matching code patterns (keywords, assignments, function calls, indentation) after a blank line
3. **Section separators** — Lines like `── O(1) — description ──` followed by code

### Box-drawing Table Conversion

CC often outputs tables with box-drawing characters:

```
┌──────────┬────────────┐
│  Column  │   Value    │
├──────────┼────────────┤
│ data     │ 123        │
└──────────┴────────────┘
```

These are automatically parsed and converted to aligned `<code>` rows with bold headers, displayed in Telegram's monospace font.

### UI Noise Filtering

The following CC TUI elements are automatically stripped:

- Separator lines (`───────`)
- Status bar (`⏵⏵`)
- Permission toggle hints (`bypass permissions`)
- Keyboard hints (`shift+tab`, `ctrl+g`, `Esc to`)
- Logo characters (✻, ▟█▙, etc.)
- Version line (`Claude Code v...`)
- Spinner/thinking indicators (✻ Thinking…, ● Processing…, etc.)
- Streaming status (`(31s · ↑ 408 tokens · thought for 2s)`)
- Empty prompts (`❯`)

## Project Structure

```
tg-claude-bridge/
├── main.go              — Entry point, HTTP server, graceful shutdown
├── config.go            — .env loading, Config struct, validation
├── bot.go               — Telegram bot (webhook, owner whitelist, message handling)
├── tmux.go              — tmux IPC (has-session, send-keys)
├── output_listener.go   — capture-pane polling, delta tracking, debounce, UI filtering
├── formatter.go         — Markdown → HTML → Telegram HTML conversion pipeline
├── go.mod               — Go module definition
├── .env.example         — Environment variable template
├── Makefile             — Build, format, lint, dev targets
├── start.sh             — One-command startup (tmux + build + run)
├── stop.sh              — Graceful shutdown script
├── start-tmux.sh        — Create persistent tmux session with CC
├── .air.toml            — Hot reload config (development)
└── .golangci.yml        — Linter configuration
```

## Development

### Prerequisites

- Go 1.23+
- [goimports](https://pkg.go.dev/golang.org/x/tools/cmd/goimports)
- [golangci-lint](https://golangci-lint.run/)
- [air](https://github.com/air-verse/air) (for hot reload)

### Commands

```sh
make build      # Build binary for current platform
make build-all  # Cross compile (linux/darwin × amd64/arm64)
make dev        # Hot reload with air
make fmt        # Format with goimports
make lint       # Lint with golangci-lint
make check      # Format + lint (CI target)
make clean      # Remove build artifacts
make help       # Show all targets
```

### Code Standards

- All comments in **English**
- Formatting: `goimports`
- Linting: `golangci-lint` (errcheck, govet, staticcheck, unused, misspell, gocritic, revive)
- Git commits: **Conventional Commits** format (`type(scope): message`)

## Technical Details

### Dependencies

| Module | Purpose |
|---|---|
| [gotgbot/v2](https://github.com/PaulSonOfLars/gotgbot) | Telegram Bot API client |
| [godotenv](https://github.com/joho/godotenv) | `.env` file loading |
| [goldmark](https://github.com/yuin/goldmark) | Markdown to HTML conversion (GFM) |

All other functionality uses Go standard library (`net/http`, `log/slog`, `os/exec`, `regexp`).

### Design Decisions

- **Separate send-keys commands**: Text and Enter are sent as separate `tmux send-keys` invocations because CC's interactive mode treats a combined Enter as a newline character, not a submit action.
- **NBSP-aware prompt detection**: CC's TUI uses non-breaking space (U+00A0) after the `❯` prompt character. The regex patterns account for this.
- **Fallback input boundary detection**: If the `❯` prompt is not visible (CC sometimes renders submitted input without it), the bot falls back to matching the exact text of the last sent message.
- **CJK-aware code detection**: Lines containing CJK characters are treated as natural text unless they also match code patterns (assignments, function calls, keywords), handling inline comments with CJK correctly.
- **No request-response mapping**: CC accepts input at any time, so there's no lock or queue. Messages are forwarded as-is and responses are detected by content change.

## Logs

```sh
# Follow logs in real-time
tail -f /tmp/tg-claude-bridge.log

# Search for errors
grep ERROR /tmp/tg-claude-bridge.log
```

## Health Check

```sh
curl http://localhost:8877/health
# {"status":"ok","timestamp":"2024-01-01T00:00:00Z"}
```

## Troubleshooting

### No response from CC

1. Check if the tmux session exists: `tmux has-session -t cc`
2. Attach and verify CC is responsive: `tmux attach -t cc`
3. Check logs: `tail -20 /tmp/tg-claude-bridge.log`
4. Restart the tmux session: `sh start-tmux.sh`

### Bot not receiving Telegram messages

1. Verify webhook is set: check logs for `"Telegram webhook set"`
2. If webhook failed (DNS resolution), restart: `sh stop.sh && sh start.sh`
3. Verify your HTTPS endpoint is accessible: `curl https://tg-bot.example.com/health`

### Garbled or missing text in responses

- CC's TUI elements are filtered by regex patterns in `output_listener.go`
- New UI patterns can be added to `uiNoisePatterns`
- Set `LOG_LEVEL=debug` to see raw extracted content

### Duplicate messages

- Ensure only one bot instance is running: `sh stop.sh` before `sh start.sh`
- The bot drops pending Telegram updates on webhook registration

### Code indentation lost

- Code must be detected as a code block to preserve whitespace
- Check if the code pattern is recognized by `isCodeLikeLine()` in `formatter.go`
- Goldmark converts code fences to `<pre><code>` which preserves whitespace

### tmux session not found

- `start.sh` automatically creates it via `start-tmux.sh`
- Manual start: `sh start-tmux.sh`
- Custom session name: set `TMUX_SESSION_NAME` in `.env`

## License

[Apache License 2.0](LICENSE)

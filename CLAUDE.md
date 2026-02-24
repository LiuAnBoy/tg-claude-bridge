# tg-claude-bridge

Telegram Bot bridging messages to a persistent Claude Code interactive session via tmux.

## Project Structure

```
main.go              — Bootstrap, HTTP server, graceful shutdown
config.go            — .env loading, Config struct, validation
bot.go               — gotgbot webhook, owner whitelist, message handler, output binding
tmux.go              — tmux exec (has-session, send-keys)
output_listener.go   — capture-pane polling, delta tracking, debounce, UI noise filter
formatter.go         — MD→HTML→Telegram HTML pipeline, code detection, table parsing
```

## Key Patterns

- **tmux bridge:** Messages sent via `tmux send-keys` (text + Enter separately); responses captured via `tmux capture-pane -p -S -500` polling
- **Separate send-keys:** Text and Enter are separate `send-keys` commands — CC interactive mode treats combined Enter as newline, not submit
- **capture-pane polling:** Polls every 500ms, extracts latest response block after last `❯` prompt line
- **NBSP-aware prompt detection:** CC uses NBSP (U+00A0) after `❯`, not regular space. `inputLineRe` uses `^❯.+` to match
- **Fallback input boundary:** When `❯` is missing, `lastSentText` exact match locates the input line
- **Delta tracking:** Tracks `sentLength` vs current response length, only sends new content to TG
- **Debounce:** Waits for CC to stop typing (default 3s) before flushing output to TG
- **UI noise filtering:** 14+ regex patterns strip CC TUI elements (separators, spinners, logo, status bar, streaming stats)
- **● marker stripping:** Strips `●` prefix and 2-space continuation indentation from response lines
- **Spinner stripping:** Inline replacement removes spinner patterns like `✻ Crystallizing…` even when mixed with content
- **Formatting pipeline:** extractLatestResponse → extractBoxTables → preprocessMarkdown → Goldmark HTML → toTelegramHTML → splitTelegramMessages
- **Code block detection:** 3 cases: language label, unlabeled (after blank line), section separator (`── ... ──`)
- **CJK-aware code detection:** Lines with CJK in inline comments (e.g., `x = 1  # 說明`) are code, not natural text
- **Box-drawing table parsing:** Tables with `│┌├└` are parsed into cells, formatted as `<code>` per row with column alignment
- **Message splitting:** Splits at paragraph boundaries; handles `<pre>` tag closure/reopening across chunks
- **IPv4 only:** HTTP transport forced IPv4 via DialContext
- **No busy lock:** CC accepts input mid-conversation; no request-response mapping
- **tmux session external:** Session created by `start-tmux.sh`, app only verifies it exists
- **CLAUDECODE unset:** `start-tmux.sh` unsets `CLAUDECODE` env var to avoid nested session detection

## Code Standards

- Comments in **English**
- **Conventional Commits**: `type(scope): message`
- `goimports` for formatting, `golangci-lint` for linting

## Commands

```sh
make build      # Build binary
make dev        # Hot reload (air)
make fmt        # Format (goimports)
make lint       # Lint (golangci-lint)
make check      # Format + lint
make build-all  # Cross compile
make clean      # Clean build artifacts
sh start.sh     # Auto-start tmux + build + run
sh stop.sh      # Graceful stop
```

## Environment

- Go 1.26, gotgbot/v2, godotenv, goldmark (GFM)
- Webhook via Cloudflare Tunnel on port 8877
- Logs: `/tmp/tg-claude-bridge.log`

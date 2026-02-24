# tg-claude-bridge Go Rewrite Plan

## Context

將 tg-claude-bridge 從 Node.js/TypeScript 改寫為 Go，目的是讓其他人可以輕鬆部署——下載單一 binary + 設定 .env 即可使用，不需安裝 Node.js。

核心邏輯不變：透過 tmux 橋接 Telegram 訊息到 Claude Code 互動式 session。

## Tech Stack

- **Language**: Go 1.23+
- **TG Bot**: gotgbot/v2 (auto-generated from TG API, webhook first-class support, zero external deps)
- **Config**: godotenv (.env loading)
- **Logging**: slog (Go stdlib)
- **HTTP**: net/http (Go stdlib)
- **Format**: goimports (gofmt + auto import sorting, 內建零配置)
- **Lint**: golangci-lint (主流 Go linter, 整合 50+ 規則)
- **Hot Reload**: air (等同 nodemon, 檔案變更自動重建+重啟)

## Project Structure

```
~/tg-claude-bridge/
├── main.go              — 程式進入點, bootstrap, graceful shutdown
├── config.go            — .env 載入, config struct
├── bot.go               — TG bot setup, webhook, owner whitelist, message handler
├── tmux.go              — tmux exec (has-session, send-keys)
├── output_listener.go   — capture-pane polling, delta tracking, debounce, UI noise filter
├── go.mod
├── go.sum
├── .env.example
├── .gitignore
├── start-tmux.sh        — 啟動 tmux + CC session
├── start.sh             — 自動啟動 tmux + build + run
├── stop.sh              — graceful stop
├── README.md
├── CLAUDE.md
├── Makefile             — build / lint / format shortcuts
├── .golangci.yml        — golangci-lint 設定檔
├── .air.toml            — air hot reload 設定檔
└── todos/
```

## Tasks

### 1. 專案初始化
- [ ] `go mod init github.com/LiuAnBoy/tg-claude-bridge`
- [ ] 安裝 dependencies: `gotgbot/v2`, `godotenv`
- [ ] 安裝 dev tools: `goimports`, `golangci-lint`, `air`
- [ ] 建立 `.gitignore` (binary, .env, dist/)
- [ ] 建立 `.env.example`
- [ ] 建立 `.golangci.yml` lint 設定
- [ ] 建立 `.air.toml` hot reload 設定

### 2. Config 模組 (`config.go`)
- [ ] 載入 .env via godotenv
- [ ] Config struct:
  - `TelegramToken` (required)
  - `TelegramOwnerID` (required, int64)
  - `TelegramWebhookURL` (required)
  - `TelegramWebhookSecret` (optional, default "")
  - `Port` (optional, default "8877")
  - `TmuxSessionName` (optional, default "cc")
  - `DebounceMs` (optional, default 3000)
  - `LogLevel` (optional, default "info")
- [ ] Validate required fields, panic on missing

### 3. tmux 模組 (`tmux.go`)
- [ ] `tmuxExec(args string) (string, error)` — 執行 tmux 指令
- [ ] `ConnectSession() error` — 驗證 session 存在
- [ ] `SendKeys(text string) error` — 送文字 + Enter（分開兩次 send-keys）
- [ ] 單引號 escape: `'` → `'\''`

### 4. Output Listener (`output_listener.go`)
- [ ] struct `OutputListener`:
  - pollInterval, debounceMs
  - sentLength, lastResponse, pendingDelta
  - output channel (`chan string`)
- [ ] `Start()` — 啟動 polling goroutine
- [ ] `capturePaneContent()` — exec `tmux capture-pane -t {session} -p -S -500`
- [ ] `extractLatestResponse(pane string) string`:
  - 找最後一個 `❯ <input>` 行
  - Strip `●` marker + 2-space continuation indent
  - Inline strip spinner patterns (`✻ Crystallizing…` 等)
  - Filter UI noise patterns (separators, logo, status bar, hints)
- [ ] Delta tracking: sentLength vs response.length
- [ ] Debounce: timer reset on new content, flush after timeout
- [ ] `Stop()` — 停止 polling, flush pending
- [ ] UI_NOISE_PATTERNS: 從 JS 版移植所有 regex

### 5. Bot 模組 (`bot.go`)
- [ ] `NewBot(cfg Config) *TgBot` — 建立 gotgbot instance
- [ ] Webhook setup: `/webhook/{secret}` path
- [ ] Owner whitelist: 只允許 ownerID 的訊息
- [ ] `handleMessage` — 收到文字訊息 → `SendKeys(text)`
- [ ] `handleHelp` — /help 指令
- [ ] `BindOutputListener(listener)` — 監聽 output channel, 送回 TG
- [ ] `truncate(text, 4096)` — TG 訊息長度限制
- [ ] Health check endpoint: `GET /health`

### 6. Main (`main.go`)
- [ ] 載入 config
- [ ] 設定 slog logger
- [ ] `ConnectSession()` 驗證 tmux
- [ ] 啟動 OutputListener
- [ ] 啟動 Bot (webhook server)
- [ ] Graceful shutdown: SIGTERM/SIGINT → stop listener → delete webhook → close server

### 7. Shell Scripts
- [ ] `start-tmux.sh` — 從 JS 版複製（一樣的邏輯）
- [ ] `start.sh` — 檢查 tmux session → go build → 啟動 binary
- [ ] `stop.sh` — graceful stop via PID file

### 8. Build, Lint & Release
- [ ] `Makefile`:
  - `build` — `go build -o tg-claude-bridge`
  - `build-all` — cross compile (linux/amd64, linux/arm64, darwin/amd64, darwin/arm64)
  - `fmt` — `goimports -w .` (格式化全部檔案)
  - `lint` — `golangci-lint run`
  - `dev` — `air` (hot reload, 等同 npm run dev)
  - `check` — fmt + lint (CI 用)
  - `clean` — 清理 binary
- [ ] GitHub Actions (optional, 之後再加):
  - On tag push → build binaries → create GitHub Release

### 9. Documentation
- [ ] `README.md` — 從 JS 版改寫，更新安裝方式（下載 binary）
- [ ] `CLAUDE.md` — 專案結構和 key patterns
- [ ] 更新 `~/CLAUDE.md` 的 tg-claude-bridge 區塊

## Verification

1. `go build -o tg-claude-bridge` 編譯成功
2. `sh start-tmux.sh` 啟動 tmux + CC
3. `./tg-claude-bridge` 啟動，log 顯示 webhook set
4. 從 Telegram 發訊息，CC 收到並回覆
5. 回覆正確串流回 Telegram，無 UI noise / spinner 殘留
6. `Ctrl+C` graceful shutdown 正常

## Notes

- 不保留 `/arg` 指令（移除）
- TG Bot library: gotgbot/v2
- 所有 regex pattern 從 JS 版 output-listener.ts 移植
- IPv4 強制: gotgbot 的 HTTP client 設定 `DialContext` family 4

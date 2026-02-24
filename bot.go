package main

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
	"github.com/PaulSonOfLars/gotgbot/v2/ext/handlers"
	"github.com/PaulSonOfLars/gotgbot/v2/ext/handlers/filters/message"
)

const maxTGMessageLength = 4096

// Bot wraps the Telegram bot and its dependencies.
type Bot struct {
	bot         *gotgbot.Bot
	cfg         Config
	webhookPath string
	dispatcher  *ext.Dispatcher
	listener    *OutputListener
}

// NewBot creates and configures a new Telegram bot.
func NewBot(cfg Config) (*Bot, error) {
	// Force IPv4 for Telegram API
	transport := &http.Transport{
		DialContext: (&net.Dialer{
			Timeout:   10 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
	}

	b, err := gotgbot.NewBot(cfg.TelegramToken, &gotgbot.BotOpts{
		BotClient: &gotgbot.BaseBotClient{
			Client:             http.Client{Transport: transport},
			DefaultRequestOpts: &gotgbot.RequestOpts{},
		},
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create bot: %w", err)
	}

	webhookPath := fmt.Sprintf("/webhook/%s", cfg.TelegramWebhookSecret)

	return &Bot{
		bot:         b,
		cfg:         cfg,
		webhookPath: webhookPath,
	}, nil
}

// setupDispatcher creates the dispatcher with handlers.
func (tb *Bot) setupDispatcher() *ext.Dispatcher {
	dispatcher := ext.NewDispatcher(&ext.DispatcherOpts{
		Error: func(_ *gotgbot.Bot, _ *ext.Context, err error) ext.DispatcherAction {
			slog.Error("Bot dispatcher error", "err", err)
			return ext.DispatcherActionNoop
		},
	})

	// Owner whitelist: group -1 runs first, rejects non-owner messages
	dispatcher.AddHandlerToGroup(handlers.NewMessage(
		func(msg *gotgbot.Message) bool {
			return msg.From == nil || msg.From.Id != tb.cfg.TelegramOwnerID
		},
		func(_ *gotgbot.Bot, ctx *ext.Context) error {
			if ctx.EffectiveUser != nil {
				slog.Debug("Ignoring message from non-owner", "userId", ctx.EffectiveUser.Id)
			}
			return ext.EndGroups
		},
	), -1)

	// Command handlers
	dispatcher.AddHandler(handlers.NewCommand("help", tb.handleHelp))

	// Text message handler
	dispatcher.AddHandler(handlers.NewMessage(message.Text, tb.handleMessage))

	return dispatcher
}

// handleHelp responds with available commands.
func (tb *Bot) handleHelp(_ *gotgbot.Bot, ctx *ext.Context) error {
	_, err := ctx.EffectiveMessage.Reply(tb.bot, strings.Join([]string{
		"Available commands:",
		"",
		"Just type — Send message to Claude Code",
		"/help — Show this help message",
	}, "\n"), nil)
	return err
}

// handleMessage sends the text to CC via tmux send-keys.
func (tb *Bot) handleMessage(_ *gotgbot.Bot, ctx *ext.Context) error {
	text := ctx.EffectiveMessage.Text
	if text == "" {
		return nil
	}

	// Record sent text for input boundary detection before sending
	if tb.listener != nil {
		tb.listener.SetLastInput(text)
	}

	if err := SendKeys(tb.cfg.TmuxSessionName, text); err != nil {
		slog.Error("Failed to send keys to tmux", "err", err)
		_, _ = ctx.EffectiveMessage.Reply(tb.bot, "Failed to send message to CC. Check server logs.", nil)
	}
	return nil
}

// BindOutputListener starts a goroutine that reads from the output channel
// and sends messages back to the owner's chat.
func (tb *Bot) BindOutputListener(listener *OutputListener) {
	tb.listener = listener
	go func() {
		for text := range listener.Output() {
			tb.sendFormattedMessage(text)
		}
	}()
}

// sendFormattedMessage sends CC output as Telegram HTML in one or more messages.
// Falls back to plain text on HTML parse errors.
func (tb *Bot) sendFormattedMessage(text string) {
	html := formatTelegramHTML(text)
	chunks := splitTelegramMessages(html)

	for _, chunk := range chunks {
		_, err := tb.bot.SendMessage(tb.cfg.TelegramOwnerID, chunk, &gotgbot.SendMessageOpts{
			ParseMode: "HTML",
		})
		if err != nil {
			slog.Warn("HTML send failed, falling back to plain text", "err", err)
			_, err = tb.bot.SendMessage(tb.cfg.TelegramOwnerID, chunk, nil)
			if err != nil {
				slog.Error("Failed to send CC output to Telegram", "err", err)
			}
		}
	}
}

// RegisterWebhook registers the webhook handler on the given mux.
func (tb *Bot) RegisterWebhook(mux *http.ServeMux) {
	tb.dispatcher = tb.setupDispatcher()

	mux.HandleFunc(tb.webhookPath, func(w http.ResponseWriter, r *http.Request) {
		var update gotgbot.Update
		if err := json.NewDecoder(r.Body).Decode(&update); err != nil {
			slog.Error("Failed to decode update", "err", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}

		err := tb.dispatcher.ProcessUpdate(tb.bot, &update, map[string]interface{}{})
		if err != nil {
			slog.Error("Failed to process update", "err", err)
		}
		w.WriteHeader(http.StatusOK)
	})

	slog.Info("Webhook handler registered", "path", tb.webhookPath)
}

// SetWebhook sets the Telegram webhook URL with retry on failure.
func (tb *Bot) SetWebhook() {
	fullURL := fmt.Sprintf("%s%s", tb.cfg.TelegramWebhookURL, tb.webhookPath)

	const maxRetries = 5
	for attempt := range maxRetries {
		_, err := tb.bot.SetWebhook(fullURL, &gotgbot.SetWebhookOpts{
			DropPendingUpdates: true,
		})
		if err == nil {
			slog.Info("Telegram webhook set", "url", fullURL)
			return
		}
		slog.Warn("Failed to set Telegram webhook, retrying...",
			"err", err, "attempt", attempt+1, "maxRetries", maxRetries)
		time.Sleep(time.Duration(attempt+1) * 5 * time.Second)
	}
	slog.Error("Exhausted retries for setting Telegram webhook")
}

// DeleteWebhook removes the Telegram webhook.
func (tb *Bot) DeleteWebhook() {
	_, err := tb.bot.DeleteWebhook(nil)
	if err != nil {
		slog.Error("Failed to delete webhook", "err", err)
		return
	}
	slog.Info("Telegram webhook removed")
}

package notifier

import (
	"context"
	"fmt"
	"net/http"
	"net/url"

	"auto-reconcile/internal/logger"
)

var log = logger.Log

type Telegram struct {
	client *http.Client
	token  string
	chatID int64
}

func New(client *http.Client, token string, chatID int64) *Telegram {
	if client == nil {
		client = http.DefaultClient
	}
	return &Telegram{client: client, token: token, chatID: chatID}
}

func (n *Telegram) Alert(ctx context.Context, text string) error {
	if n.token == "" || n.chatID == 0 {
		return fmt.Errorf("telegram notifier not configured")
	}
	base := fmt.Sprintf("https://api.telegram.org/bot%s/sendMessage", n.token)
	vals := url.Values{}
	vals.Set("chat_id", fmt.Sprintf("%d", n.chatID))
	vals.Set("text", text)
	endpoint := base + "?" + vals.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	resp, err := n.client.Do(req)
	if err != nil {
		return fmt.Errorf("telegram send: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("telegram responded %s", resp.Status)
	}
	log.WithField("message", text).Info("Telegram notification sent")
	return nil
}

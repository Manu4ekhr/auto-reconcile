package dbtpay

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"auto-reconcile/internal/entity"
	"auto-reconcile/internal/logger"
)

// Adapter инкапсулирует работу с API DBTPay.
type Adapter struct {
	client    *http.Client
	baseURL   string
	partnerID string
}

func New(client *http.Client, baseURL string, partnerID string) *Adapter {
	if client == nil {
		client = http.DefaultClient
	}
	return &Adapter{
		client:    client,
		baseURL:   baseURL,
		partnerID: partnerID,
	}
}

// FetchTransactions запрашивает транзакции за указанную дату.
// DBTPay ожидает from_date/to_date в формате YYYY-MM-DD и partner_id.
// Дополнительно: требуется X-Hash = SHA256("from_date=...&to_date=...&partner_id=...&secret=...").
func (a *Adapter) FetchTransactions(ctx context.Context, date time.Time) ([]entity.Transaction, error) {
	log := logger.Log

	day := date.Format("2006-01-02") // 2024-02-24

	secret := os.Getenv("DBTPAY_SECRET")
	if secret == "" {
		return nil, fmt.Errorf("DBTPAY_SECRET is not set (required to compute X-Hash)")
	}

	endpoint := fmt.Sprintf("%s/transactions", strings.TrimSuffix(a.baseURL, "/"))
	u, err := url.Parse(endpoint)
	if err != nil {
		return nil, fmt.Errorf("parse dbtpay base url: %w", err)
	}

	// query-параметры, которые реально уходят на сервер
	q := u.Query()
	q.Set("from_date", day)
	q.Set("to_date", day)
	q.Set("partner_id", a.partnerID)

	// Каноническая строка (важен порядок!)
	canonical := fmt.Sprintf(
		"from_date=%s&to_date=%s&partner_id=%s&secret=%s",
		day, day, a.partnerID, secret,
	)

	// SHA256 -> hex
	sum := sha256.Sum256([]byte(canonical))
	xHash := hex.EncodeToString(sum[:])

	if os.Getenv("DBTPAY_HASH_DEBUG") == "1" {
		log.WithFields(map[string]interface{}{
			"canonical": canonical,
			"xhash":     xHash,
		}).Debug("DBTPay hash computed")
	}

	// Куда класть хэш
	useHeader := strings.EqualFold(os.Getenv("DBTPAY_HASH_IN_HEADER"), "true") ||
		os.Getenv("DBTPAY_HASH_IN_HEADER") == "1"

	if useHeader {
		u.RawQuery = q.Encode()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("X-Hash", xHash)

		log.WithFields(map[string]interface{}{
			"url":     u.String(),
			"header":  "X-Hash",
			"partner": a.partnerID,
			"from":    day,
			"to":      day,
		}).Info("DBTPay request (header hash)")

		resp, err := a.client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("request dbtpay: %w", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode >= 400 {
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
			return nil, fmt.Errorf("dbtpay responded %s: %s", resp.Status, string(body))
		}

		var payload []entity.Transaction
		if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
			return nil, fmt.Errorf("decode dbtpay response: %w", err)
		}
		for i := range payload {
			payload[i].Source = "vendor"
		}
		log.WithField("count", len(payload)).Info("DBTPay transactions fetched")
		return payload, nil
	}

	// Хэш в query (по умолчанию)
	q.Set("X-Hash", xHash)
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}

	log.WithFields(map[string]interface{}{
		"url":     u.String(),
		"partner": a.partnerID,
		"from":    day,
		"to":      day,
	}).Info("DBTPay request (query hash)")

	resp, err := a.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request dbtpay: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return nil, fmt.Errorf("dbtpay responded %s: %s", resp.Status, string(body))
	}

	var payload []entity.Transaction
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, fmt.Errorf("decode dbtpay response: %w", err)
	}
	for i := range payload {
		payload[i].Source = "vendor"
	}
	log.WithField("count", len(payload)).Info("DBTPay transactions fetched")
	return payload, nil
}

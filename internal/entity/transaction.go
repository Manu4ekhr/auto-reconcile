package entity

import (
	"time"

	"github.com/google/uuid"
)

type Transaction struct {
	ID uuid.UUID `db:"id"`
	Date      time.Time `json:"date"`     // RFC3339
	Amount    Decimal   `json:"amount"`   // 2dp
	Currency  string    `json:"currency"` // "TJS"
	Account   string    `json:"account"`
	PaymentID string    `json:"payment_id,omitempty"` // optional
	HumoID    string    `json:"humo_id"`
	Source    string    `json:"source"` // "agent"|"vendor"
}

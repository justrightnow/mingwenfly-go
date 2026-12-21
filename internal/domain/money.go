package domain

import (
	"encoding/json"
	"fmt"

	"github.com/shopspring/decimal"
)

// Money is an immutable decimal amount tagged with an ISO-4217-like code.
type Money struct {
	Amount   decimal.Decimal `json:"-"`
	Currency string          `json:"currency"`
}

// NewMoney parses a decimal string and a currency code.
func NewMoney(amount, currency string) (Money, error) {
	d, err := decimal.NewFromString(amount)
	if err != nil {
		return Money{}, fmt.Errorf("invalid amount %q: %w", amount, err)
	}
	if currency == "" {
		return Money{}, fmt.Errorf("currency is required")
	}
	return Money{Amount: d, Currency: currency}, nil
}

// Add returns m+n, rejecting different currencies.
func (m Money) Add(n Money) (Money, error) {
	if m.Currency != n.Currency {
		return Money{}, fmt.Errorf("currency mismatch: %s vs %s", m.Currency, n.Currency)
	}
	return Money{Amount: m.Amount.Add(n.Amount), Currency: m.Currency}, nil
}

// Negate returns -m.
func (m Money) Negate() Money {
	return Money{Amount: m.Amount.Neg(), Currency: m.Currency}
}

// String returns a fixed decimal representation.
func (m Money) String() string {
	return m.Amount.StringFixed(2)
}

// MarshalJSON emits money as {"amount":"12.34","currency":"CNY"}.
func (m Money) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Amount   string `json:"amount"`
		Currency string `json:"currency"`
	}{m.String(), m.Currency})
}

// UnmarshalJSON parses money from {"amount":"12.34","currency":"CNY"}.
func (m *Money) UnmarshalJSON(data []byte) error {
	var raw struct {
		Amount   string `json:"amount"`
		Currency string `json:"currency"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	parsed, err := NewMoney(raw.Amount, raw.Currency)
	if err != nil {
		return err
	}
	*m = parsed
	return nil
}

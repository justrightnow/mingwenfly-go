package store

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/justrightnow/mingwenfly-go/internal/domain"
	"github.com/shopspring/decimal"
)

func (s *Store) UpsertExchangeRate(ctx context.Context, in domain.ExchangeRate) (domain.ExchangeRate, error) {
	if in.Source == "" || in.Target == "" || in.Source == in.Target {
		return domain.ExchangeRate{}, errors.New("source and target currencies must differ")
	}
	rate, err := decimal.NewFromString(in.Rate)
	if err != nil || rate.LessThanOrEqual(decimal.Zero) {
		return domain.ExchangeRate{}, errors.New("rate must be a positive decimal")
	}
	if in.ID == "" {
		in.ID = uuid.NewString()
	}
	if in.Date.IsZero() {
		in.Date = time.Now().UTC().Truncate(24 * time.Hour)
	}
	in.CreatedAt = time.Now().UTC()
	in.Rate = rate.String()
	dateKey := in.Date.Format("2006-01-02")
	err = s.exec(ctx, `INSERT INTO exchange_rates(id,source,target,rate,rate_date,provider,created_at)
		VALUES (?,?,?,?,?,?,?)
		ON CONFLICT(source,target,rate_date) DO UPDATE SET rate=excluded.rate, provider=excluded.provider`,
		in.ID, in.Source, in.Target, in.Rate, dateKey, in.Provider, in.CreatedAt.Format(time.RFC3339Nano))
	return in, err
}

func (s *Store) GetExchangeRate(ctx context.Context, source, target string, date time.Time) (domain.ExchangeRate, error) {
	if source == target {
		return domain.ExchangeRate{Source: source, Target: target, Rate: "1"}, nil
	}
	var e domain.ExchangeRate
	var rateDate, created string
	err := s.queryRow(ctx, `SELECT id,source,target,rate,rate_date,provider,created_at FROM exchange_rates
		WHERE source=? AND target=? AND rate_date<=? ORDER BY rate_date DESC LIMIT 1`,
		source, target, date.Format("2006-01-02")).
		Scan(&e.ID, &e.Source, &e.Target, &e.Rate, &rateDate, &e.Provider, &created)
	if err != nil {
		return domain.ExchangeRate{}, err
	}
	e.Date, _ = time.Parse("2006-01-02", rateDate)
	e.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	return e, nil
}

func (s *Store) ListExchangeRates(ctx context.Context) ([]domain.ExchangeRate, error) {
	rows, err := s.query(ctx, `SELECT id,source,target,rate,rate_date,provider,created_at FROM exchange_rates ORDER BY source,target,rate_date`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.ExchangeRate
	for rows.Next() {
		var e domain.ExchangeRate
		var date, created string
		if err := rows.Scan(&e.ID, &e.Source, &e.Target, &e.Rate, &date, &e.Provider, &created); err != nil {
			return nil, err
		}
		e.Date, _ = time.Parse("2006-01-02", date)
		e.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		out = append(out, e)
	}
	return out, rows.Err()
}

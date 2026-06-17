package analyst

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

type PriceTarget struct {
	Ticker         string
	ProviderSymbol string
	Consensus      float64
	High           float64
	Low            float64
	Median         float64
	CurrentPrice   float64
	UpsidePercent  float64
	Source         string
	UpdatedAt      string
}

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository {
	repo := &Repository{db: db}

	if err := repo.EnsureSchema(context.Background()); err != nil {
		panic(err)
	}

	return repo
}

func (r *Repository) EnsureSchema(ctx context.Context) error {
	if _, err := r.db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS analyst_price_targets (
			ticker TEXT PRIMARY KEY,
			provider_symbol TEXT NOT NULL DEFAULT '',
			consensus REAL NOT NULL DEFAULT 0,
			high REAL NOT NULL DEFAULT 0,
			low REAL NOT NULL DEFAULT 0,
			median REAL NOT NULL DEFAULT 0,
			current_price REAL NOT NULL DEFAULT 0,
			upside_percent REAL NOT NULL DEFAULT 0,
			source TEXT NOT NULL DEFAULT '',
			updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
		);
	`); err != nil {
		return err
	}

	columns := map[string]string{
		"provider_symbol": "TEXT NOT NULL DEFAULT ''",
		"consensus":       "REAL NOT NULL DEFAULT 0",
		"high":            "REAL NOT NULL DEFAULT 0",
		"low":             "REAL NOT NULL DEFAULT 0",
		"median":          "REAL NOT NULL DEFAULT 0",
		"current_price":   "REAL NOT NULL DEFAULT 0",
		"upside_percent":  "REAL NOT NULL DEFAULT 0",
		"source":          "TEXT NOT NULL DEFAULT ''",
		"updated_at":      "TEXT NOT NULL DEFAULT ''",
	}

	for column, definition := range columns {
		exists, err := r.columnExists(ctx, "analyst_price_targets", column)
		if err != nil {
			return err
		}
		if exists {
			continue
		}

		if _, err := r.db.ExecContext(ctx, fmt.Sprintf(
			"ALTER TABLE analyst_price_targets ADD COLUMN %s %s",
			column,
			definition,
		)); err != nil {
			return err
		}
	}

	return nil
}

func (r *Repository) columnExists(ctx context.Context, table string, column string) (bool, error) {
	rows, err := r.db.QueryContext(ctx, "PRAGMA table_info("+table+")")
	if err != nil {
		return false, err
	}
	defer rows.Close()

	for rows.Next() {
		var cid int
		var name string
		var dataType string
		var notNull int
		var defaultValue sql.NullString
		var primaryKey int

		if err := rows.Scan(&cid, &name, &dataType, &notNull, &defaultValue, &primaryKey); err != nil {
			return false, err
		}
		if strings.EqualFold(name, column) {
			return true, nil
		}
	}

	if err := rows.Err(); err != nil {
		return false, err
	}

	return false, nil
}

func (r *Repository) Upsert(ctx context.Context, target PriceTarget) error {
	ticker := strings.ToUpper(strings.TrimSpace(target.Ticker))

	_, err := r.db.ExecContext(ctx, `
		INSERT INTO analyst_price_targets (
			ticker,
			provider_symbol,
			consensus,
			high,
			low,
			median,
			current_price,
			upside_percent,
			source,
			updated_at
		)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP)
		ON CONFLICT(ticker) DO UPDATE SET
			provider_symbol = excluded.provider_symbol,
			consensus = excluded.consensus,
			high = excluded.high,
			low = excluded.low,
			median = excluded.median,
			current_price = excluded.current_price,
			upside_percent = excluded.upside_percent,
			source = excluded.source,
			updated_at = CURRENT_TIMESTAMP;
	`,
		ticker,
		strings.TrimSpace(target.ProviderSymbol),
		target.Consensus,
		target.High,
		target.Low,
		target.Median,
		target.CurrentPrice,
		target.UpsidePercent,
		target.Source,
	)

	return err
}

func (r *Repository) GetByTicker(ctx context.Context, ticker string) (PriceTarget, bool, error) {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))

	var target PriceTarget

	err := r.db.QueryRowContext(ctx, `
		SELECT
			ticker,
			COALESCE(provider_symbol, ''),
			consensus,
			COALESCE(high, 0),
			COALESCE(low, 0),
			COALESCE(median, 0),
			current_price,
			upside_percent,
			source,
			updated_at
		FROM analyst_price_targets
		WHERE ticker = ?;
	`, ticker).Scan(
		&target.Ticker,
		&target.ProviderSymbol,
		&target.Consensus,
		&target.High,
		&target.Low,
		&target.Median,
		&target.CurrentPrice,
		&target.UpsidePercent,
		&target.Source,
		&target.UpdatedAt,
	)

	if err == sql.ErrNoRows {
		return PriceTarget{}, false, nil
	}

	if err != nil {
		return PriceTarget{}, false, err
	}

	return target, true, nil
}

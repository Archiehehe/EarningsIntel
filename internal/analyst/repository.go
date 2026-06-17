package analyst

import (
	"context"
	"database/sql"
	"strings"
)

type PriceTarget struct {
	Ticker        string
	Consensus     float64
	CurrentPrice  float64
	UpsidePercent float64
	Source        string
	UpdatedAt     string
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
	_, err := r.db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS analyst_price_targets (
			ticker TEXT PRIMARY KEY,
			consensus REAL NOT NULL DEFAULT 0,
			current_price REAL NOT NULL DEFAULT 0,
			upside_percent REAL NOT NULL DEFAULT 0,
			source TEXT NOT NULL DEFAULT '',
			updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
		);
	`)

	return err
}

func (r *Repository) Upsert(ctx context.Context, target PriceTarget) error {
	ticker := strings.ToUpper(strings.TrimSpace(target.Ticker))

	_, err := r.db.ExecContext(ctx, `
		INSERT INTO analyst_price_targets (
			ticker,
			consensus,
			current_price,
			upside_percent,
			source,
			updated_at
		)
		VALUES (?, ?, ?, ?, ?, CURRENT_TIMESTAMP)
		ON CONFLICT(ticker) DO UPDATE SET
			consensus = excluded.consensus,
			current_price = excluded.current_price,
			upside_percent = excluded.upside_percent,
			source = excluded.source,
			updated_at = CURRENT_TIMESTAMP;
	`,
		ticker,
		target.Consensus,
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
			consensus,
			current_price,
			upside_percent,
			source,
			updated_at
		FROM analyst_price_targets
		WHERE ticker = ?;
	`, ticker).Scan(
		&target.Ticker,
		&target.Consensus,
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

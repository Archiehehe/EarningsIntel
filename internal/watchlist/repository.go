package watchlist

import (
	"context"
	"database/sql"
	"strings"
)

type Item struct {
	ID          int64
	Ticker      string
	CompanyName string
	CreatedAt   string
}

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) List(ctx context.Context) ([]Item, error) {
	rows, err := r.db.QueryContext(ctx, `
SELECT id, ticker, company_name, created_at
FROM watchlist
ORDER BY ticker ASC
`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []Item

	for rows.Next() {
		var item Item

		if err := rows.Scan(&item.ID, &item.Ticker, &item.CompanyName, &item.CreatedAt); err != nil {
			return nil, err
		}

		items = append(items, item)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return items, nil
}

func (r *Repository) Create(ctx context.Context, ticker string, companyName string) error {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))
	companyName = strings.TrimSpace(companyName)

	if companyName == "" {
		companyName = ticker
	}

	_, err := r.db.ExecContext(ctx, `
INSERT INTO watchlist (ticker, company_name)
VALUES (?, ?)
ON CONFLICT(ticker) DO UPDATE SET
company_name = excluded.company_name
`, ticker, companyName)

	return err
}

func (r *Repository) Delete(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, `
DELETE FROM watchlist
WHERE id = ?
`, id)

	return err
}

func (r *Repository) DeleteAll(ctx context.Context) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM watchlist`)
	return err
}

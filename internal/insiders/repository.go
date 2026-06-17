package insiders

import (
	"context"
	"database/sql"
	"strings"
)

type Transaction struct {
	ID               int64
	Ticker           string
	FilingDate       string
	TransactionDate  string
	Name             string
	TransactionCode  string
	TransactionLabel string
	Shares           int64
	Price            float64
	Value            float64
	CreatedAt        string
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
CREATE TABLE IF NOT EXISTS insider_transactions (
id INTEGER PRIMARY KEY AUTOINCREMENT,
ticker TEXT NOT NULL,
filing_date TEXT NOT NULL,
transaction_date TEXT NOT NULL,
name TEXT NOT NULL,
transaction_code TEXT,
transaction_label TEXT,
shares INTEGER,
price REAL,
value REAL,
created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);
`); err != nil {
		return err
	}

	_, err := r.db.ExecContext(ctx, `
CREATE INDEX IF NOT EXISTS idx_insider_transactions_ticker_date
ON insider_transactions(ticker, transaction_date DESC, filing_date DESC);
`)
	return err
}

func (r *Repository) ReplaceForTicker(ctx context.Context, ticker string, transactions []Transaction) error {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM insider_transactions WHERE ticker = ?`, ticker); err != nil {
		tx.Rollback()
		return err
	}

	for _, transaction := range transactions {
		transaction.Ticker = ticker

		_, err := tx.ExecContext(ctx, `
INSERT INTO insider_transactions (
ticker,
filing_date,
transaction_date,
name,
transaction_code,
transaction_label,
shares,
price,
value
)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
`,
			transaction.Ticker,
			transaction.FilingDate,
			transaction.TransactionDate,
			transaction.Name,
			transaction.TransactionCode,
			transaction.TransactionLabel,
			transaction.Shares,
			transaction.Price,
			transaction.Value,
		)
		if err != nil {
			tx.Rollback()
			return err
		}
	}

	return tx.Commit()
}

func (r *Repository) ListRecentByTicker(ctx context.Context, ticker string, limit int) ([]Transaction, error) {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))
	if limit <= 0 {
		limit = 10
	}

	rows, err := r.db.QueryContext(ctx, `
SELECT
id,
ticker,
COALESCE(filing_date, ''),
COALESCE(transaction_date, ''),
COALESCE(name, ''),
COALESCE(transaction_code, ''),
COALESCE(transaction_label, ''),
COALESCE(shares, 0),
COALESCE(price, 0),
COALESCE(value, 0),
created_at
FROM insider_transactions
WHERE ticker = ?
ORDER BY transaction_date DESC, filing_date DESC, id DESC
LIMIT ?
`, ticker, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var transactions []Transaction

	for rows.Next() {
		var transaction Transaction

		if err := rows.Scan(
			&transaction.ID,
			&transaction.Ticker,
			&transaction.FilingDate,
			&transaction.TransactionDate,
			&transaction.Name,
			&transaction.TransactionCode,
			&transaction.TransactionLabel,
			&transaction.Shares,
			&transaction.Price,
			&transaction.Value,
			&transaction.CreatedAt,
		); err != nil {
			return nil, err
		}

		transactions = append(transactions, transaction)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return transactions, nil
}

func CountBuySell(transactions []Transaction) (buys int, sells int) {
	for _, transaction := range transactions {
		label := strings.ToLower(strings.TrimSpace(transaction.TransactionLabel))
		code := strings.ToLower(strings.TrimSpace(transaction.TransactionCode))

		if strings.Contains(label, "purchase") || strings.Contains(label, "buy") || code == "p" || code == "buy" {
			buys++
			continue
		}

		if strings.Contains(label, "sale") || strings.Contains(label, "sell") || code == "s" || code == "sell" {
			sells++
		}
	}

	return buys, sells
}

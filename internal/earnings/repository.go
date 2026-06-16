package earnings

import (
	"context"
	"database/sql"
	"strings"
)

type Event struct {
	ID            int64
	Ticker        string
	EventDate     string
	Quarter       string
	EPSEstimate   string
	EPSActual     string
	ReactionPct   string
	Reaction1DPct string
	Reaction3DPct string
	Reaction1WPct string
	Notes         string
	CreatedAt     string
}

type PortfolioEvent struct {
	Ticker        string
	CompanyName   string
	EventDate     string
	Quarter       string
	EPSEstimate   string
	EPSActual     string
	Reaction1DPct string
	Reaction3DPct string
	Reaction1WPct string
	Notes         string
}

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) ListByTicker(ctx context.Context, ticker string) ([]Event, error) {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))

	rows, err := r.db.QueryContext(ctx, `
SELECT
id,
ticker,
event_date,
COALESCE(quarter, ''),
COALESCE(eps_estimate, ''),
COALESCE(eps_actual, ''),
COALESCE(reaction_pct, ''),
COALESCE(reaction_1d_pct, 'n/a'),
COALESCE(reaction_3d_pct, 'n/a'),
COALESCE(reaction_1w_pct, 'n/a'),
COALESCE(notes, ''),
created_at
FROM earnings_events
WHERE ticker = ?
ORDER BY event_date DESC
`, ticker)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var events []Event

	for rows.Next() {
		var event Event

		if err := rows.Scan(
			&event.ID,
			&event.Ticker,
			&event.EventDate,
			&event.Quarter,
			&event.EPSEstimate,
			&event.EPSActual,
			&event.ReactionPct,
			&event.Reaction1DPct,
			&event.Reaction3DPct,
			&event.Reaction1WPct,
			&event.Notes,
			&event.CreatedAt,
		); err != nil {
			return nil, err
		}

		events = append(events, event)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return events, nil
}

func (r *Repository) ListPortfolioEventsAsc(ctx context.Context, startDate string, endDate string) ([]PortfolioEvent, error) {
	return r.listPortfolioEvents(ctx, startDate, endDate, "ASC")
}

func (r *Repository) ListPortfolioEventsDesc(ctx context.Context, startDate string, endDate string) ([]PortfolioEvent, error) {
	return r.listPortfolioEvents(ctx, startDate, endDate, "DESC")
}

func (r *Repository) ListPortfolioEvents(ctx context.Context, startDate string, endDate string) ([]PortfolioEvent, error) {
	return r.ListPortfolioEventsAsc(ctx, startDate, endDate)
}

func (r *Repository) listPortfolioEvents(ctx context.Context, startDate string, endDate string, direction string) ([]PortfolioEvent, error) {
	orderDirection := "ASC"
	if strings.ToUpper(strings.TrimSpace(direction)) == "DESC" {
		orderDirection = "DESC"
	}

	query := `
SELECT
e.ticker,
COALESCE(w.company_name, e.ticker),
e.event_date,
COALESCE(e.quarter, ''),
COALESCE(e.eps_estimate, ''),
COALESCE(e.eps_actual, ''),
COALESCE(e.reaction_1d_pct, 'n/a'),
COALESCE(e.reaction_3d_pct, 'n/a'),
COALESCE(e.reaction_1w_pct, 'n/a'),
COALESCE(e.notes, '')
FROM earnings_events e
LEFT JOIN watchlist w ON w.ticker = e.ticker
WHERE e.event_date >= ?
  AND e.event_date <= ?
ORDER BY e.event_date ` + orderDirection + `, e.ticker ASC
`

	rows, err := r.db.QueryContext(ctx, query, startDate, endDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var events []PortfolioEvent

	for rows.Next() {
		var event PortfolioEvent

		if err := rows.Scan(
			&event.Ticker,
			&event.CompanyName,
			&event.EventDate,
			&event.Quarter,
			&event.EPSEstimate,
			&event.EPSActual,
			&event.Reaction1DPct,
			&event.Reaction3DPct,
			&event.Reaction1WPct,
			&event.Notes,
		); err != nil {
			return nil, err
		}

		events = append(events, event)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return events, nil
}

func (r *Repository) Create(ctx context.Context, event Event) error {
	event.Ticker = strings.ToUpper(strings.TrimSpace(event.Ticker))

	_, err := r.db.ExecContext(ctx, `
INSERT INTO earnings_events (
ticker,
event_date,
quarter,
eps_estimate,
eps_actual,
reaction_pct,
reaction_1d_pct,
reaction_3d_pct,
reaction_1w_pct,
notes
)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
`,
		event.Ticker,
		event.EventDate,
		event.Quarter,
		event.EPSEstimate,
		event.EPSActual,
		event.ReactionPct,
		event.Reaction1DPct,
		event.Reaction3DPct,
		event.Reaction1WPct,
		event.Notes,
	)

	return err
}

func (r *Repository) ReplaceForTicker(ctx context.Context, ticker string, events []Event) error {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM earnings_events WHERE ticker = ?`, ticker); err != nil {
		tx.Rollback()
		return err
	}

	for _, event := range events {
		event.Ticker = ticker

		_, err := tx.ExecContext(ctx, `
INSERT INTO earnings_events (
ticker,
event_date,
quarter,
eps_estimate,
eps_actual,
reaction_pct,
reaction_1d_pct,
reaction_3d_pct,
reaction_1w_pct,
notes
)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
`,
			event.Ticker,
			event.EventDate,
			event.Quarter,
			event.EPSEstimate,
			event.EPSActual,
			event.ReactionPct,
			event.Reaction1DPct,
			event.Reaction3DPct,
			event.Reaction1WPct,
			event.Notes,
		)
		if err != nil {
			tx.Rollback()
			return err
		}
	}

	return tx.Commit()
}

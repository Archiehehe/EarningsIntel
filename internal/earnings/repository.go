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

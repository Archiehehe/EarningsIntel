package database

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

func Open(path string) (*sql.DB, error) {
	tursoURL := strings.TrimSpace(os.Getenv("TURSO_DATABASE_URL"))
	tursoToken := strings.TrimSpace(os.Getenv("TURSO_AUTH_TOKEN"))

	if tursoURL != "" && tursoToken != "" {
		return openTurso(tursoURL, tursoToken)
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, err
	}

	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}

	if err := db.Ping(); err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(5)
	db.SetMaxIdleConns(2)

	if _, err := db.Exec("PRAGMA busy_timeout = 5000"); err != nil {
		return nil, err
	}

	if err := migrate(db); err != nil {
		return nil, err
	}

	return db, nil
}

func openTurso(tursoURL string, tursoToken string) (*sql.DB, error) {
	dsn := tursoURL + "?authToken=" + tursoToken

	db, err := sql.Open("libsql", dsn)
	if err != nil {
		return nil, fmt.Errorf("turso connection failed: %w", err)
	}

	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("turso ping failed: %w", err)
	}
	db.SetMaxOpenConns(5)
	db.SetMaxIdleConns(2)

	if _, err := db.Exec("PRAGMA busy_timeout = 5000"); err != nil {
		return nil, err
	}

	if err := migrate(db); err != nil {
		return nil, err
	}

	return db, nil
}

func migrate(db *sql.DB) error {
	queries := []string{
		`
CREATE TABLE IF NOT EXISTS watchlist (
id INTEGER PRIMARY KEY AUTOINCREMENT,
ticker TEXT NOT NULL UNIQUE,
company_name TEXT,
created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);`,
		`
CREATE TABLE IF NOT EXISTS earnings_events (
id INTEGER PRIMARY KEY AUTOINCREMENT,
ticker TEXT NOT NULL,
event_date TEXT NOT NULL,
eps_estimate TEXT,
eps_actual TEXT,
reaction_pct TEXT,
reaction_1d_pct TEXT,
reaction_3d_pct TEXT,
reaction_1w_pct TEXT,
notes TEXT,
created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);`,
		`
CREATE TABLE IF NOT EXISTS ir_confirmation_cache (
id INTEGER PRIMARY KEY,
symbol TEXT NOT NULL,
expected_date DATE NOT NULL,
confirmed INTEGER NOT NULL DEFAULT 0,
source_url TEXT,
notes TEXT,
checked_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
UNIQUE(symbol, expected_date)
);`,
		`
CREATE TABLE IF NOT EXISTS confirmed_calendar_cache (
id INTEGER PRIMARY KEY,
symbol TEXT NOT NULL,
earnings_date DATE NOT NULL,
source_name TEXT NOT NULL,
source_url TEXT,
confirmed INTEGER NOT NULL DEFAULT 0,
checked_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
UNIQUE(symbol, earnings_date, source_name)
);`,
	}

	for _, query := range queries {
		if _, err := db.Exec(query); err != nil {
			return err
		}
	}

	earningsColumns := []struct {
		name string
		typ  string
	}{
		{name: "reaction_1d_pct", typ: "TEXT"},
		{name: "reaction_3d_pct", typ: "TEXT"},
		{name: "reaction_1w_pct", typ: "TEXT"},
	}

	for _, column := range earningsColumns {
		if err := ensureColumn(db, "earnings_events", column.name, column.typ); err != nil {
			return err
		}
	}

	watchlistColumns := []struct {
		name string
		typ  string
	}{
		{name: "ticker_type", typ: "TEXT NOT NULL DEFAULT 'unknown'"},
	}

	for _, column := range watchlistColumns {
		if err := ensureColumn(db, "watchlist", column.name, column.typ); err != nil {
			return err
		}
	}

	if err := ensureUniqueIndex(db, "earnings_events", "idx_earnings_unique_ticker_date", "ticker", "event_date"); err != nil {
		return err
	}

	return nil
}

func ensureColumn(db *sql.DB, table string, column string, columnType string) error {
	rows, err := db.Query(fmt.Sprintf("PRAGMA table_info(%s)", table))
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var (
			cid        int
			name       string
			typ        string
			notNull    int
			defaultVal sql.NullString
			pk         int
		)

		if err := rows.Scan(&cid, &name, &typ, &notNull, &defaultVal, &pk); err != nil {
			return err
		}

		if name == column {
			return nil
		}
	}

	if err := rows.Err(); err != nil {
		return err
	}

	_, err = db.Exec(fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", table, column, columnType))
	return err
}

func ensureUniqueIndex(db *sql.DB, table string, indexName string, columns ...string) error {
	colList := strings.Join(columns, ", ")
	var count int
	db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='index' AND name=?", indexName).Scan(&count)
	if count == 0 {
		_, err := db.Exec(fmt.Sprintf("CREATE UNIQUE INDEX IF NOT EXISTS %s ON %s(%s)", indexName, table, colList))
		return err
	}
	return nil
}



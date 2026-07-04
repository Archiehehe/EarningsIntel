package tickeridentity

import (
	"context"
	"database/sql"
	"strings"
)

type Profile struct {
	InputTicker     string
	CompanyName     string
	WebsiteURL      string
	Exchange        string
	Country         string
	Currency        string
	SecurityType    string
	IsForeignIssuer bool
	IsADR           bool
	ProviderName    string
	ProviderSymbol  string
	UpdatedAt       string
}

type Alias struct {
	InputTicker    string
	ProviderName   string
	ProviderSymbol string
	CompanyName    string
	AliasType      string
	UpdatedAt      string
}

type Resolution struct {
	Profile    Profile
	Aliases    []Alias
	Candidates map[string][]string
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
CREATE TABLE IF NOT EXISTS ticker_profiles (
input_ticker TEXT PRIMARY KEY,
company_name TEXT NOT NULL DEFAULT '',
website_url TEXT NOT NULL DEFAULT '',
exchange TEXT NOT NULL DEFAULT '',
country TEXT NOT NULL DEFAULT '',
currency TEXT NOT NULL DEFAULT '',
security_type TEXT NOT NULL DEFAULT '',
is_foreign_issuer INTEGER NOT NULL DEFAULT 0,
is_adr INTEGER NOT NULL DEFAULT 0,
provider_name TEXT NOT NULL DEFAULT '',
provider_symbol TEXT NOT NULL DEFAULT '',
updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);
`); err != nil {
		return err
	}

	if _, err := r.db.ExecContext(ctx, `
CREATE TABLE IF NOT EXISTS ticker_aliases (
input_ticker TEXT NOT NULL,
provider_name TEXT NOT NULL,
provider_symbol TEXT NOT NULL,
company_name TEXT NOT NULL DEFAULT '',
alias_type TEXT NOT NULL DEFAULT '',
updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
PRIMARY KEY (input_ticker, provider_name, provider_symbol)
);
`); err != nil {
		return err
	}

	if _, err := r.db.ExecContext(ctx, `
CREATE INDEX IF NOT EXISTS idx_ticker_aliases_input_provider
ON ticker_aliases(input_ticker, provider_name);
`); err != nil {
		return err
	}

	exists, err := r.columnExists(ctx, "ticker_aliases", "company_name")
	if err != nil {
		return err
	}
	if !exists {
		if _, err := r.db.ExecContext(ctx, `ALTER TABLE ticker_aliases ADD COLUMN company_name TEXT NOT NULL DEFAULT ''`); err != nil {
			return err
		}
	}

	exists, err = r.columnExists(ctx, "ticker_profiles", "website_url")
	if err != nil {
		return err
	}
	if !exists {
		if _, err := r.db.ExecContext(ctx, `ALTER TABLE ticker_profiles ADD COLUMN website_url TEXT NOT NULL DEFAULT ''`); err != nil {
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

func (r *Repository) UpsertProfile(ctx context.Context, profile Profile) error {
	profile.InputTicker = normalizeTicker(profile.InputTicker)
	profile.ProviderSymbol = strings.TrimSpace(profile.ProviderSymbol)

	_, err := r.db.ExecContext(ctx, `
INSERT INTO ticker_profiles (
input_ticker,
company_name,
website_url,
exchange,
country,
currency,
security_type,
is_foreign_issuer,
is_adr,
provider_name,
provider_symbol,
updated_at
)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP)
ON CONFLICT(input_ticker) DO UPDATE SET
company_name = excluded.company_name,
website_url = excluded.website_url,
exchange = excluded.exchange,
country = excluded.country,
currency = excluded.currency,
security_type = excluded.security_type,
is_foreign_issuer = excluded.is_foreign_issuer,
is_adr = excluded.is_adr,
provider_name = excluded.provider_name,
provider_symbol = excluded.provider_symbol,
updated_at = CURRENT_TIMESTAMP;
`,
		profile.InputTicker,
		strings.TrimSpace(profile.CompanyName),
		strings.TrimSpace(profile.WebsiteURL),
		strings.TrimSpace(profile.Exchange),
		strings.TrimSpace(profile.Country),
		strings.TrimSpace(profile.Currency),
		strings.TrimSpace(profile.SecurityType),
		boolInt(profile.IsForeignIssuer),
		boolInt(profile.IsADR),
		strings.TrimSpace(profile.ProviderName),
		profile.ProviderSymbol,
	)

	return err
}

func (r *Repository) GetProfile(ctx context.Context, ticker string) (Profile, bool, error) {
	ticker = normalizeTicker(ticker)

	var profile Profile
	var isForeign int
	var isADR int

	err := r.db.QueryRowContext(ctx, `
SELECT
input_ticker,
company_name,
website_url,
exchange,
country,
currency,
security_type,
is_foreign_issuer,
is_adr,
provider_name,
provider_symbol,
updated_at
FROM ticker_profiles
WHERE input_ticker = ?;
`, ticker).Scan(
		&profile.InputTicker,
		&profile.CompanyName,
		&profile.WebsiteURL,
		&profile.Exchange,
		&profile.Country,
		&profile.Currency,
		&profile.SecurityType,
		&isForeign,
		&isADR,
		&profile.ProviderName,
		&profile.ProviderSymbol,
		&profile.UpdatedAt,
	)
	if err == sql.ErrNoRows {
		return Profile{}, false, nil
	}
	if err != nil {
		return Profile{}, false, err
	}

	profile.IsForeignIssuer = isForeign != 0
	profile.IsADR = isADR != 0

	return profile, true, nil
}

func (r *Repository) UpsertAlias(ctx context.Context, alias Alias) error {
	alias.InputTicker = normalizeTicker(alias.InputTicker)
	alias.ProviderName = normalizeProvider(alias.ProviderName)
	alias.ProviderSymbol = strings.TrimSpace(alias.ProviderSymbol)
	if alias.InputTicker == "" || alias.ProviderName == "" || alias.ProviderSymbol == "" {
		return nil
	}

	_, err := r.db.ExecContext(ctx, `
INSERT INTO ticker_aliases (
input_ticker,
provider_name,
provider_symbol,
company_name,
alias_type,
updated_at
)
VALUES (?, ?, ?, ?, ?, CURRENT_TIMESTAMP)
ON CONFLICT(input_ticker, provider_name, provider_symbol) DO UPDATE SET
company_name = excluded.company_name,
alias_type = excluded.alias_type,
updated_at = CURRENT_TIMESTAMP;
`,
		alias.InputTicker,
		alias.ProviderName,
		alias.ProviderSymbol,
		strings.TrimSpace(alias.CompanyName),
		strings.TrimSpace(alias.AliasType),
	)

	return err
}

func (r *Repository) ListAliases(ctx context.Context, ticker string) ([]Alias, error) {
	ticker = normalizeTicker(ticker)

	rows, err := r.db.QueryContext(ctx, `
SELECT
input_ticker,
provider_name,
provider_symbol,
COALESCE(company_name, ''),
alias_type,
updated_at
FROM ticker_aliases
WHERE input_ticker = ?
ORDER BY provider_name ASC, updated_at DESC, provider_symbol ASC;
`, ticker)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	aliases := []Alias{}
	for rows.Next() {
		var alias Alias
		if err := rows.Scan(&alias.InputTicker, &alias.ProviderName, &alias.ProviderSymbol, &alias.CompanyName, &alias.AliasType, &alias.UpdatedAt); err != nil {
			return nil, err
		}
		aliases = append(aliases, alias)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return aliases, nil
}

func normalizeTicker(ticker string) string {
	return strings.ToUpper(strings.TrimSpace(ticker))
}

func normalizeProvider(provider string) string {
	return strings.ToLower(strings.TrimSpace(provider))
}

func boolInt(value bool) int {
	if value {
		return 1
	}

	return 0
}

# Earnings Intel

Earnings Intel is a production-grade, free and open-source R Shiny dashboard for earnings-driven investors.

It tracks portfolio/watchlist earnings events, reported results, post-earnings reactions, insider activity, ticker-level research, and catalyst priority using public sources plus centrally configured provider APIs where available.

## Architecture

- R Shiny app deployable to shinyapps.io.
- Flat-file storage only under `data/`.
- No SQL, database service, local daemon, or paid hosting dependency.
- Provider keys are app/deployment configuration, never end-user requirements.
- The app launches with zero provider keys and uses API providers automatically when configured.
- Public SEC endpoints are used for insider filings.

## Main Nav

- Dashboard
- Portfolio & Watchlist
- Calendar
- Insiders
- Catalyst

Portfolio and Watchlist live together under Portfolio & Watchlist. Ticker detail is a linked drill-down opened from ticker pills. There is no top-level Ticker tab.

## Data Files

The app creates these files with headers only when missing:

- `data/portfolio.csv`
- `data/watchlist.csv`
- `data/ticker_metadata.csv`
- `data/upcoming_earnings.csv`
- `data/reported_earnings.csv`
- `data/reaction_windows.csv`
- `data/insider_transactions.csv`
- `data/insider_summaries.csv`
- `data/prices_cache.csv`
- `data/provider_runs.csv`
- `data/source_conflicts.csv`
- `data/settings.json`

No fake rows are created.

## Run

```bash
Rscript -e "shiny::runApp('.', launch.browser=TRUE)"
```

## Install Packages

```bash
Rscript install.R
```

## Public Data Limitations

Free public sources and free-tier provider APIs may be incomplete, delayed, malformed, blocked, or rate-limited. Provider failures are logged in `provider_runs.csv`; they are not rendered as financial data. Missing values render as `--`. Projected earnings dates are estimated from cached historical cadence and should be verified before trading decisions.

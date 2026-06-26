# Earnings Intel

Production-grade R Shiny dashboard for earnings-driven investors. Tracks portfolio/watchlist earnings events, reported results with EPS estimates & beat/miss, post-earnings price reactions (1D/3D/1W), insider transactions from multiple public sources, news catalysts, and ticker-level research with analyst forecasts and TradingView charts.

## Features

### Dashboard
- **Gateway cards** — 5 jump links to Portfolio, Calendar, Insiders, Catalyst, and Research
- **Metrics cards** — Tracked Symbols, Upcoming (90d), Recently Reported (90d), Insider Rows, Analyst Forecasts, Catalyst News
- **Workspace coverage** — Snapshot list of all counts
- **Jump buttons** — Quick navigation to refresh earnings, insiders, catalyst, or research a ticker

### Portfolio
- **Add positions** — Paste tickers (space/comma/tab/newline separated) into a text area with batch upsert
- **Clear portfolio** — One-click wipe all positions
- **Tracked positions table** — Ticker pill, Company name, Latest Earnings date, per-row Delete button with loading state
- **Per-device isolation** — Portfolio data scoped by browser UUID via localStorage

### Watchlist
- **Add symbols** — Same bulk paste as portfolio, plus optional notes field per symbol
- **Clear watchlist** — One-click wipe
- **Watchlist table** — Symbol pill, Company, Latest Earnings, per-row Delete with loading state
- **Per-device isolation** — Same UUID-based scoping as portfolio

### Earnings Calendar
- **Scope toggle** — Portfolio / Watchlist / All
- **Refresh pipeline**:
  1. Preflight company metadata resolution
  2. Upcoming earnings from Nasdaq + optional APIs (Finnhub, FMP, Alpha Vantage) + MarketWatch fallback
  3. Projection engine — estimates dates from historical quarterly cadence for symbols missing upcoming data
  4. Reported earnings from FMP + SEC EDGAR fallback + optional APIs
  5. Price reactions (1D/3D/1W) via Yahoo Finance → Twelve Data → Stooq cascade
  6. Source conflict detection and logging to `source_conflicts.csv`
- **Metrics** — Upcoming count, Reported count, Next 14 Days
- **Upcoming table** — Date, Ticker pill, Company, EPS Estimate
- **Reported table** — Date, Ticker pill, Company, Estimate, Actual, Beat/Miss label, 1D%, 3D%, 1W% reaction

### Insider Activity
#### Single Ticker
- **Load from cache** or **Refresh** from live sources
- **7 metrics** — 3M Bought, 3M Sold, 3M Net, 12M Net, Open-Market Buys, Open-Market Sells, Latest Filing
- **Summary table** — Shares Bought/Sold/Net for 3M and 12M periods
- **Transactions table** — Insider name, Role, Date, Transaction label, Badge (open_market_buy/sell, award, exercise, etc.), Shares, Price, Value, Filing Date
- **Multi-source chain** — GuruFocus → Nasdaq → SEC EDGAR (tries in order, deduplicates with GF priority)
- **Transaction classification** — Maps SEC codes (P, S, A, M, F, D, G) to human labels and badge colors
- **External source** — Nasdaq insider activity iframe

#### Scope (Portfolio / Watchlist)
- **Scope toggle** + **Period filter** (30d/90d/180d/12m) + **Type filter** (All / Buys / Sells / Open-market only)
- **6 metrics** — Tracked Symbols, Latest Filing, Open-Market Buys, Open-Market Sells, Net Shares, Total Value
- **Transactions table** — Same columns as single ticker, filtered by scope, period, and type
- **External source** — GuruFocus insider summary link

### Catalyst News
- **Scope toggle** — Portfolio / Watchlist / All
- **News refresh** — 7 parallel sources per symbol:
  1. SEC EDGAR filings Atom feed
  2. PR Newswire (Google News RSS)
  3. Business Wire (Google News RSS)
  4. Nasdaq RSS
  5. Google News fallback RSS
  6. Alpha Vantage NEWS_SENTIMENT (if key configured)
  7. Finnhub company-news (if key configured)
- **Metrics** — Tracked Symbols, News Items, Symbols with News
- **News feed table** — Date, Ticker pill (clickable navigates to Research), Headline (linked), Source
- **Batch refresh** — Processes symbols in configurable batch sizes (default 12)

### Catalyst Scoring
Each symbol receives a 0–100 score based on:
- **Urgency** (max 35pts) — Days until event: `max(0, 35 - days * 0.8)`
- **Event confidence** (max 20pts) — CONFIRMED=20, ESTIMATED=14, PROJECTED=7
- **Source confidence** (max 5pts) — HIGH=5, MEDIUM=2, LOW=0
- **Historical reaction** (max 20pts) — `min(20, abs(reaction) * 2)`
- **Insider attention** (max 10pts) — `min(10, abs(insider_net))`
- **Completeness** (max 10pts) — Data completeness score
- **Penalties** — PROJECTED (−8), source conflict (−12)
- Generates human-readable primary reason (e.g. "Earnings in 5 days; high historical reaction")

### Research / Ticker Detail
- **Ticker lookup** — Text input + Research button + Enter key support
- **6 metric cards** — Valid Events, Upcoming, Reported, Insiders (X buys / Y sells), Consensus PT, Latest EPS (beat/miss label)
- **TradingView chart** — Embedded daily candlestick chart, dark theme, auto-detected exchange (NYSE/NASDAQ/AMEX/OTC)
- **Upcoming earnings** — Single-row date + EPS estimate
- **Analyst forecasts** — Consensus PT, High, Low, Median, Current Price, Upside %, Rating, Analyst count
  - Primary source: FMP price-target API (if key configured)
  - Fallback: MarketBeat forecast scraping (no key needed)
- **Earnings history table** — Date, Estimate, Actual, 1D%, 3D%, 1W% (up to 12 quarters configurable)
- **Insider activity table** — Last 8 transactions with navigate-to-Insiders button
- **External links** — TipRanks AI analysis, MarketBeat forecast
- **Refresh ticker** — One-click full earnings + forecast refresh

### Settings
- **Calendar upcoming days** (1–365, default 90)
- **Calendar reported days** (1–365, default 90)
- **Ticker history quarters** (1–40, default 12)
- **SEC user agent** — Configurable for EDGAR requests
- **Cache TTL** — 24 hours default
- Settings persisted to `data/settings.json`

## Architecture

- **R Shiny** — Deployable to shinyapps.io or any Shiny server
- **Flat CSV storage** — No database, SQL, or paid hosting required
- **Per-device isolation** — Portfolio and watchlist scoped by browser UUID via `localStorage('ei_device_id')`, stored under `data/devices/{uuid}/`
- **Hash-free URL routing** — Query-string-based via `session$updateQueryString()` with `popstate` back/forward support. Direct URL loading parses `?page=` parameter. Routes: `/?page=` (Dashboard), `/research`, `/lists/portfolio`, `/lists/watchlist`, `/calendar`, `/insiders`, `/catalyst`, `/ticker/SYM`
- **All API providers optional** — App launches with zero keys, uses free public sources automatically
- **Price source cascade** — Yahoo Finance (free, no key) → Twelve Data (optional key) → Stooq (free, no key)
- **Insider source cascade** — GuruFocus (scraped HTML) → Nasdaq (scraped HTML) → SEC EDGAR (Forms 3/4/5 via submissions API)
- **Log redaction** — API keys, tokens, and authorization headers redacted from all log output
- **Dark theme** — Pure black background (`#000000`), monochrome UI with blue accents

## Optional API Keys

| Variable | Provider | Used For |
|----------|----------|----------|
| `FINNHUB_API_KEY` | Finnhub | Upcoming earnings calendar, company news |
| `FMP_API_KEY` | Financial Modeling Prep | Upcoming calendar, reported earnings, analyst price targets |
| `ALPHA_VANTAGE_API_KEY` | Alpha Vantage | Upcoming calendar, reported earnings, news sentiment |
| `TWELVE_DATA_API_KEY` | Twelve Data | Historical prices (fallback after Yahoo), reported earnings |
| `EARNINGS_API_KEY` | EarningsAPI | Reported earnings |
| `API_NINJAS_API_KEY` | API Ninjas | Reported earnings fallback |
| `FRED_API_KEY` | FRED | (reserved for future use) |
| `SIMFIN_API_KEY` | SimFin | (reserved for future use) |
| `SENTISENSE_API_KEY` | SentiSense | (reserved for future use) |
| `SEC_API_KEY` | SEC API | (reserved for future use) |

Without any keys, the app uses: Yahoo Finance, Stooq, Nasdaq calendar API, GuruFocus, SEC EDGAR, MarketWatch, MarketBeat, Google News RSS, and other free public sources.

## Setup

### Requirements
R >= 4.0 with packages: shiny, bslib, DT, httr2, rvest, dplyr, tidyr, purrr, stringr, lubridate, readr, jsonlite, htmltools, shinycssloaders, scales, glue

### Install & Run
```bash
Rscript install.R
Rscript -e "shiny::runApp('.', launch.browser=TRUE)"
```

### API Keys (optional)
Copy `.env.example` → `.Renviron` and fill in keys. The app works without any keys.

## Project Structure

```
app.R                  Entry point, UI layout, server, URL routing
R/
  config.R             App configuration, API key names, default settings
  storage.R            CSV read/write, device isolation, store schema
  earnings_refresh.R   Full earnings refresh pipeline (upcoming + reported + reactions)
  earnings_merge.R     Event deduplication, source conflict detection
  earnings_projection.R  Projected date estimation from historical cadence
  earnings_tables.R    Workspace tables, calendar tables, coverage summaries
  prices_refresh.R     Price fetching (Yahoo → Twelve → Stooq), reaction calculation
  reactions.R          Reaction window math (1D/3D/1W returns)
  insiders_sec.R       Insider fetch orchestration, source chain logic
  insiders_classify.R  Transaction code mapping and badge generation
  providers_gurufocus.R    GuruFocus insider scraper
  providers_nasdaq.R       Nasdaq insider + calendar scraper
  providers_sec.R          SEC EDGAR filings and company facts parsers
  providers_optional_apis.R  Finnhub, FMP, Alpha Vantage, Twelve Data, etc.
  providers_yahoo.R         Yahoo Finance chart API parser
  providers_stooq.R         Stooq historical prices parser
  providers_forecast.R      FMP + MarketBeat analyst forecast fetcher
  providers_news.R          News aggregation from 7 parallel sources
  providers_marketwatch.R   MarketWatch earnings calendar scraper
  providers_company_resolver.R  Company name and exchange resolution
  catalyst_score.R      Catalyst scoring algorithm and reason generator
  catalyst_tables.R     Catalyst news feed table
  ticker_detail_model.R Ticker detail data assembly and table builders
  research_refresh.R    Research ticker refresh orchestration
  pages_home.R          Dashboard page content
  pages_portfolio.R     Portfolio page content
  pages_watchlist.R     Watchlist page content
  pages_calendar.R      Earnings Calendar page content
  pages_insiders.R      Insiders page content
  pages_catalyst.R      Catalyst page content
  pages_research.R      Research page content
  pages_ticker_detail.R Ticker detail shell layout
  pages_settings.R      Settings page content
  pages_lists.R         Nav wrapper for portfolio + watchlist
  ui_components.R       Reusable UI components (cards, pills, buttons, tables)
  utils_http.R          HTTP helpers, parallel fetching, log redaction
  utils_tickers.R       Ticker normalization and validation
  utils_dates.R         Calendar window functions
  utils_formatting.R    Number/date/currency formatting
  utils_numeric.R       Numeric cleaning helpers
www/app.css            Custom dark theme stylesheet
tests/                 testthat test suite
data/                  Runtime CSV storage (gitignored)
.Renviron              Local API keys (gitignored)
.rscignore             Deployment exclusions
install.R              Package installer
```

## Deployment

### shinyapps.io
```r
rsconnect::deployApp(
  appDir = ".",
  appName = "EarningsIntel",
  forceUpdate = TRUE
)
```

Frame embedding is explicitly allowed via `shinyOptions(frame_options = "allow")` in `app.R`.

## Data Files

| File | Scope | Description |
|------|-------|-------------|
| `data/devices/{uuid}/portfolio.csv` | Per-device | Portfolio positions |
| `data/devices/{uuid}/watchlist.csv` | Per-device | Watchlist symbols |
| `data/upcoming_earnings.csv` | Shared | Upcoming earnings events |
| `data/reported_earnings.csv` | Shared | Historical reported earnings |
| `data/reaction_windows.csv` | Shared | Post-earnings price reactions |
| `data/insider_transactions.csv` | Shared | Insider transaction records |
| `data/insider_summaries.csv` | Shared | Per-symbol insider aggregates |
| `data/prices_cache.csv` | Shared | Cached historical prices |
| `data/analyst_forecasts.csv` | Shared | Analyst price targets |
| `data/news_items.csv` | Shared | Catalyst news items |
| `data/provider_runs.csv` | Shared | Refresh operation logs |
| `data/source_conflicts.csv` | Shared | Data source conflict records |
| `data/settings.json` | Shared | User preferences |

## Limitations

- Free public sources may be incomplete, delayed, malformed, blocked, or rate-limited. Provider failures are logged in `provider_runs.csv`; they are not rendered as financial data
- Projected earnings dates are estimated from historical quarterly cadence and should be verified before trading
- Missing values render as `--`. Source conflicts are flagged in the catalyst scoring system
- SEC EDGAR endpoint is rate-limited and used only as a fallback after GuruFocus and Nasdaq
- Not financial advice — for research purposes only

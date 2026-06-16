# Insider + Earnings Reaction Tracker

A Go + HTMX + templ web app for tracking tickers, earnings reactions, and insider activity.

## Current features

- Go web server
- Chi routing
- templ HTML rendering
- Pico CSS styling
- SQLite local database
- Persistent watchlist
- Add ticker
- Delete ticker
- Environment-based config

## Tech stack

- Go
- Chi
- templ
- HTMX
- Pico CSS
- SQLite

## Local development

Run:

go run .\cmd\web

Then open:

http://localhost:8080

## Environment variables

PORT=8080
DATABASE_PATH=./data/app.db

## Project structure

cmd/web              app entrypoint
internal/config      environment config
internal/database    SQLite connection and migration
internal/watchlist   watchlist repository
templates            templ UI components
data                 local SQLite database, ignored by Git

## Next planned features

- Better dashboard UI
- HTMX partial updates
- Ticker detail page
- Earnings event table
- Insider transaction table
- External finance data integration
- Deployment to Koyeb

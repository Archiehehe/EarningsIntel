package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"insider-earnings-tracker/internal/insiders"
	"insider-earnings-tracker/internal/marketdata"

	"github.com/go-chi/chi/v5"
)

func registerInsiderRoutes(router chi.Router, db *sql.DB, clients earningsClients) {
	router.Post("/ticker/{ticker}/insiders/sync", func(w http.ResponseWriter, r *http.Request) {
		ticker := strings.ToUpper(strings.TrimSpace(chi.URLParam(r, "ticker")))
		if ticker == "" {
			http.Error(w, "ticker is required", http.StatusBadRequest)
			return
		}

		count, err := refreshTickerInsiders(r.Context(), db, clients, ticker)
		if err != nil {
			log.Printf("insider sync failed for %s: %v", ticker, err)
			http.Redirect(w, r, "/ticker/"+ticker+"?sync=error", http.StatusSeeOther)
			return
		}

		if count == 0 {
			http.Redirect(w, r, "/ticker/"+ticker+"?sync=insiders_empty", http.StatusSeeOther)
			return
		}

		http.Redirect(w, r, "/ticker/"+ticker+"?sync=insiders_success", http.StatusSeeOther)
	})
}

func ensureTickerInsiders(
	ctx context.Context,
	db *sql.DB,
	clients earningsClients,
	ticker string,
) (int, error) {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))
	if ticker == "" {
		return 0, fmt.Errorf("ticker is required")
	}

	insiderRepo := insiders.NewRepository(db)
	transactions, err := insiderRepo.ListRecentByTicker(ctx, ticker, 10)
	if err != nil {
		return 0, err
	}

	if len(transactions) > 0 && !insiderTransactionsAreStale(transactions, 24*time.Hour) {
		return 0, nil
	}

	return syncTickerInsiders(ctx, clients.securitiesDBInsiders, insiderRepo, ticker)
}

func refreshTickerInsiders(
	ctx context.Context,
	db *sql.DB,
	clients earningsClients,
	ticker string,
) (int, error) {
	insiderRepo := insiders.NewRepository(db)
	return syncTickerInsiders(ctx, clients.securitiesDBInsiders, insiderRepo, ticker)
}

func syncTickerInsiders(
	ctx context.Context,
	client *marketdata.SecuritiesDBInsiderClient,
	insiderRepo *insiders.Repository,
	ticker string,
) (int, error) {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))
	if ticker == "" {
		return 0, fmt.Errorf("ticker is required")
	}
	if client == nil {
		return 0, fmt.Errorf("SecuritiesDB insider client is not configured")
	}

	transactions, err := client.FetchTransactions(ctx, ticker)
	if err != nil {
		log.Printf("SecuritiesDB insider provider failed for %s: %v", ticker, err)
		return 0, err
	}

	if err := insiderRepo.ReplaceForTicker(ctx, ticker, transactions); err != nil {
		return 0, err
	}

	log.Printf("SecuritiesDB insider sync saved ticker=%s transactions=%d", ticker, len(transactions))

	return len(transactions), nil
}

func insiderTransactionsAreStale(transactions []insiders.Transaction, maxAge time.Duration) bool {
	if len(transactions) == 0 {
		return true
	}

	newest := time.Time{}
	for _, transaction := range transactions {
		createdAt, ok := parseSQLiteTimestamp(transaction.CreatedAt)
		if !ok {
			return true
		}
		if createdAt.After(newest) {
			newest = createdAt
		}
	}

	return newest.IsZero() || time.Since(newest) > maxAge
}

func loadRecentInsiders(r *http.Request, db *sql.DB, ticker string, limit int) []insiders.Transaction {
	insiderRepo := insiders.NewRepository(db)

	transactions, err := insiderRepo.ListRecentByTicker(r.Context(), ticker, limit)
	if err != nil {
		log.Printf("failed to load insider transactions for %s: %v", ticker, err)
		return nil
	}

	return transactions
}

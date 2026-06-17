package main

import (
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"strings"

	"insider-earnings-tracker/internal/insiders"
	"insider-earnings-tracker/internal/marketdata"

	"github.com/go-chi/chi/v5"
)

func registerInsiderRoutes(router chi.Router, db *sql.DB) {
	insiderRepo := insiders.NewRepository(db)
	securitiesDBInsiders := marketdata.NewSecuritiesDBInsiderClient()

	router.Post("/ticker/{ticker}/insiders/sync", func(w http.ResponseWriter, r *http.Request) {
		ticker := strings.ToUpper(strings.TrimSpace(chi.URLParam(r, "ticker")))
		if ticker == "" {
			http.Error(w, "ticker is required", http.StatusBadRequest)
			return
		}

		count, err := syncTickerInsiders(r, securitiesDBInsiders, insiderRepo, ticker)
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

func syncTickerInsiders(
	r *http.Request,
	client *marketdata.SecuritiesDBInsiderClient,
	insiderRepo *insiders.Repository,
	ticker string,
) (int, error) {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))
	if ticker == "" {
		return 0, fmt.Errorf("ticker is required")
	}

	transactions, err := client.FetchTransactions(r.Context(), ticker)
	if err != nil {
		return 0, err
	}

	if err := insiderRepo.ReplaceForTicker(r.Context(), ticker, transactions); err != nil {
		return 0, err
	}

	log.Printf("SecuritiesDB insider sync returned %d transactions for %s", len(transactions), ticker)

	return len(transactions), nil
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

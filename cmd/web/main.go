package main

import (
	"fmt"
	"log"
	"net/http"
	"strings"

	"insider-earnings-tracker/internal/config"
	"insider-earnings-tracker/internal/database"
	"insider-earnings-tracker/internal/earnings"
	"insider-earnings-tracker/internal/marketdata"
	"insider-earnings-tracker/internal/watchlist"
	"insider-earnings-tracker/templates"

	"github.com/go-chi/chi/v5"
)

func main() {
	cfg := config.Load()

	db, err := database.Open(cfg.DatabasePath)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	watchlistRepo := watchlist.NewRepository(db)
	earningsRepo := earnings.NewRepository(db)
	fmpClient := marketdata.NewFMPEarningsClient(cfg.FMPAPIKey)
	alphaClient := marketdata.NewAlphaVantageEarningsClient(cfg.AlphaVantageAPIKey)

	r := chi.NewRouter()

	r.Handle("/static/*", http.StripPrefix("/static/", http.FileServer(http.Dir("./static"))))

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "ok")
	})

	r.Get("/", func(w http.ResponseWriter, r *http.Request) {
		templates.Layout("Home", nil).Render(r.Context(), w)
	})

	r.Get("/watchlist", func(w http.ResponseWriter, r *http.Request) {
		items, err := watchlistRepo.List(r.Context())
		if err != nil {
			http.Error(w, "failed to load watchlist", http.StatusInternalServerError)
			return
		}

		templates.Layout("Watchlist", items).Render(r.Context(), w)
	})

	r.Post("/watchlist", func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			http.Error(w, "invalid form", http.StatusBadRequest)
			return
		}

		ticker := strings.ToUpper(strings.TrimSpace(r.FormValue("ticker")))

		if ticker == "" {
			http.Error(w, "ticker is required", http.StatusBadRequest)
			return
		}

		companyName, err := marketdata.LookupCompanyName(r.Context(), ticker)
		if err != nil {
			log.Printf("company lookup failed for %s: %v", ticker, err)
			companyName = ticker
		}

		if err := watchlistRepo.Create(r.Context(), ticker, companyName); err != nil {
			http.Error(w, "failed to save ticker", http.StatusInternalServerError)
			return
		}

		http.Redirect(w, r, "/watchlist", http.StatusSeeOther)
	})

	r.Post("/watchlist/{id}/delete", func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")

		if err := watchlistRepo.Delete(r.Context(), id); err != nil {
			http.Error(w, "failed to delete ticker", http.StatusInternalServerError)
			return
		}

		http.Redirect(w, r, "/watchlist", http.StatusSeeOther)
	})

	r.Get("/ticker/{ticker}", func(w http.ResponseWriter, r *http.Request) {
		ticker := strings.ToUpper(strings.TrimSpace(chi.URLParam(r, "ticker")))

		if ticker == "" {
			http.Error(w, "ticker is required", http.StatusBadRequest)
			return
		}

		events, err := earningsRepo.ListByTicker(r.Context(), ticker)
		if err != nil {
			http.Error(w, "failed to load earnings events", http.StatusInternalServerError)
			return
		}

		syncMessage := ""
		switch r.URL.Query().Get("sync") {
		case "success":
			syncMessage = "Earnings synced successfully."
		case "missing_provider":
			syncMessage = "No earnings provider key found. Add FMP_API_KEY or ALPHA_VANTAGE_API_KEY to .env."
		case "error":
			syncMessage = "Earnings sync failed across all providers. Check terminal logs."
		}

		templates.TickerPage(ticker, events, syncMessage).Render(r.Context(), w)
	})

	r.Post("/ticker/{ticker}/earnings/sync", func(w http.ResponseWriter, r *http.Request) {
		ticker := strings.ToUpper(strings.TrimSpace(chi.URLParam(r, "ticker")))

		if ticker == "" {
			http.Error(w, "ticker is required", http.StatusBadRequest)
			return
		}

		if cfg.FMPAPIKey == "" && cfg.AlphaVantageAPIKey == "" {
			http.Redirect(w, r, "/ticker/"+ticker+"?sync=missing_provider", http.StatusSeeOther)
			return
		}

		var events []earnings.Event

		if cfg.FMPAPIKey != "" {
			fmpEvents, err := fmpClient.FetchEarnings(r.Context(), ticker)
			if err != nil {
				log.Printf("FMP earnings sync failed for %s: %v", ticker, err)
			} else {
				events = fmpEvents
				log.Printf("FMP earnings sync returned %d events for %s", len(events), ticker)
			}
		}

		if len(events) == 0 && cfg.AlphaVantageAPIKey != "" {
			alphaEvents, err := alphaClient.FetchEarnings(r.Context(), ticker)
			if err != nil {
				log.Printf("Alpha Vantage earnings sync failed for %s: %v", ticker, err)
			} else {
				events = alphaEvents
				log.Printf("Alpha Vantage earnings sync returned %d events for %s", len(events), ticker)
			}
		}

		if len(events) == 0 {
			http.Redirect(w, r, "/ticker/"+ticker+"?sync=error", http.StatusSeeOther)
			return
		}

		if err := earningsRepo.ReplaceForTicker(r.Context(), ticker, events); err != nil {
			log.Printf("saving earnings events failed for %s: %v", ticker, err)
			http.Redirect(w, r, "/ticker/"+ticker+"?sync=error", http.StatusSeeOther)
			return
		}

		http.Redirect(w, r, "/ticker/"+ticker+"?sync=success", http.StatusSeeOther)
	})

	addr := ":" + cfg.Port
	log.Printf("server running on http://localhost%s", addr)

	if err := http.ListenAndServe(addr, r); err != nil {
		log.Fatal(err)
	}
}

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
	"insider-earnings-tracker/internal/tickers"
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
	fmpCalendarClient := marketdata.NewFMPEarningsCalendarClient(cfg.FMPAPIKey)
	alphaClient := marketdata.NewAlphaVantageEarningsClient(cfg.AlphaVantageAPIKey)
	alphaCalendarClient := marketdata.NewAlphaVantageCalendarClient(cfg.AlphaVantageAPIKey)
	priceClient := marketdata.NewTwelveDataPriceClient(cfg.TwelveDataAPIKey)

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

		input := r.FormValue("tickers")
		if input == "" {
			input = r.FormValue("ticker")
		}

		parsedTickers := tickers.ParseMany(input)

		if len(parsedTickers) == 0 {
			http.Error(w, "at least one ticker is required", http.StatusBadRequest)
			return
		}

		for _, ticker := range parsedTickers {
			companyName, err := marketdata.LookupCompanyName(r.Context(), ticker)
			if err != nil {
				log.Printf("company lookup failed for %s: %v", ticker, err)
				companyName = ticker
			}

			if err := watchlistRepo.Create(r.Context(), ticker, companyName); err != nil {
				log.Printf("failed to save ticker %s: %v", ticker, err)
			}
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

	r.Post("/watchlist/clear", func(w http.ResponseWriter, r *http.Request) {
		if err := watchlistRepo.DeleteAll(r.Context()); err != nil {
			http.Error(w, "failed to clear watchlist", http.StatusInternalServerError)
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
		case "success_no_reactions":
			syncMessage = "Earnings synced. Price reactions could not be calculated because Twelve Data is missing or unavailable."
		case "calendar_success":
			syncMessage = "Upcoming earnings calendar event synced."
		case "missing_provider":
			syncMessage = "No earnings provider key found. Add FMP_API_KEY or ALPHA_VANTAGE_API_KEY to .env."
		case "error":
			syncMessage = "No earnings history or calendar events were found across providers. Check terminal logs."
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
		fromCalendar := false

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

		if len(events) == 0 && cfg.FMPAPIKey != "" {
			fmpCalendarEvents, err := fmpCalendarClient.FetchCalendarEarnings(r.Context(), ticker)
			if err != nil {
				log.Printf("FMP calendar sync failed for %s: %v", ticker, err)
			} else {
				events = fmpCalendarEvents
				fromCalendar = len(events) > 0
				log.Printf("FMP calendar sync returned %d events for %s", len(events), ticker)
			}
		}

		if len(events) == 0 && cfg.AlphaVantageAPIKey != "" {
			alphaCalendarEvents, err := alphaCalendarClient.FetchCalendarEarnings(r.Context(), ticker)
			if err != nil {
				log.Printf("Alpha Vantage calendar sync failed for %s: %v", ticker, err)
			} else {
				events = alphaCalendarEvents
				fromCalendar = len(events) > 0
				log.Printf("Alpha Vantage calendar sync returned %d events for %s", len(events), ticker)
			}
		}

		if len(events) == 0 {
			http.Redirect(w, r, "/ticker/"+ticker+"?sync=error", http.StatusSeeOther)
			return
		}

		reactionsCalculated := false

		if !fromCalendar && cfg.TwelveDataAPIKey != "" {
			points, err := priceClient.FetchDailyPrices(r.Context(), ticker)
			if err != nil {
				log.Printf("Twelve Data price sync failed for %s: %v", ticker, err)
			} else {
				for i := range events {
					reactions := marketdata.CalculateReactions(points, events[i].EventDate)
					events[i].Reaction1DPct = reactions.OneDay
					events[i].Reaction3DPct = reactions.ThreeDay
					events[i].Reaction1WPct = reactions.OneWeek
					events[i].ReactionPct = reactions.OneDay
				}

				reactionsCalculated = true
				log.Printf("calculated price reactions for %d earnings events for %s", len(events), ticker)
			}
		}

		if !reactionsCalculated {
			for i := range events {
				events[i].Reaction1DPct = "n/a"
				events[i].Reaction3DPct = "n/a"
				events[i].Reaction1WPct = "n/a"
				if events[i].ReactionPct == "" {
					events[i].ReactionPct = "n/a"
				}
			}
		}

		if err := earningsRepo.ReplaceForTicker(r.Context(), ticker, events); err != nil {
			log.Printf("saving earnings events failed for %s: %v", ticker, err)
			http.Redirect(w, r, "/ticker/"+ticker+"?sync=error", http.StatusSeeOther)
			return
		}

		if fromCalendar {
			http.Redirect(w, r, "/ticker/"+ticker+"?sync=calendar_success", http.StatusSeeOther)
			return
		}

		if reactionsCalculated {
			http.Redirect(w, r, "/ticker/"+ticker+"?sync=success", http.StatusSeeOther)
			return
		}

		http.Redirect(w, r, "/ticker/"+ticker+"?sync=success_no_reactions", http.StatusSeeOther)
	})

	addr := ":" + cfg.Port
	log.Printf("server running on http://localhost%s", addr)

	if err := http.ListenAndServe(addr, r); err != nil {
		log.Fatal(err)
	}
}

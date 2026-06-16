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

type earningsClients struct {
	fmp           *marketdata.FMPEarningsClient
	fmpCalendar   *marketdata.FMPEarningsCalendarClient
	alpha         *marketdata.AlphaVantageEarningsClient
	alphaCalendar *marketdata.AlphaVantageCalendarClient
	prices        *marketdata.TwelveDataPriceClient
}

func main() {
	cfg := config.Load()

	db, err := database.Open(cfg.DatabasePath)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	watchlistRepo := watchlist.NewRepository(db)
	earningsRepo := earnings.NewRepository(db)

	clients := earningsClients{
		fmp:           marketdata.NewFMPEarningsClient(cfg.FMPAPIKey),
		fmpCalendar:   marketdata.NewFMPEarningsCalendarClient(cfg.FMPAPIKey),
		alpha:         marketdata.NewAlphaVantageEarningsClient(cfg.AlphaVantageAPIKey),
		alphaCalendar: marketdata.NewAlphaVantageCalendarClient(cfg.AlphaVantageAPIKey),
		prices:        marketdata.NewTwelveDataPriceClient(cfg.TwelveDataAPIKey),
	}

	r := chi.NewRouter()

	r.Handle("/static/*", http.StripPrefix("/static/", http.FileServer(http.Dir("./static"))))

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "ok")
	})

	r.Get("/", func(w http.ResponseWriter, r *http.Request) {
		templates.Layout("Home", nil, "").Render(r.Context(), w)
	})

	r.Get("/watchlist", func(w http.ResponseWriter, r *http.Request) {
		items, err := watchlistRepo.List(r.Context())
		if err != nil {
			http.Error(w, "failed to load watchlist", http.StatusInternalServerError)
			return
		}

		bulkMessage := ""

		switch r.URL.Query().Get("bulk") {
		case "done":
			bulkMessage = fmt.Sprintf(
				"Bulk sync finished: %s synced, %s failed.",
				r.URL.Query().Get("synced"),
				r.URL.Query().Get("failed"),
			)
		case "missing_provider":
			bulkMessage = "No earnings provider key found. Add FMP_API_KEY or ALPHA_VANTAGE_API_KEY to .env."
		case "added":
			bulkMessage = fmt.Sprintf("%s tickers added.", r.URL.Query().Get("count"))
		}

		templates.Layout("Watchlist", items, bulkMessage).Render(r.Context(), w)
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

			if strings.TrimSpace(companyName) == "" {
				companyName = ticker
			}

			if err := watchlistRepo.Create(r.Context(), ticker, companyName); err != nil {
				log.Printf("failed to save ticker %s: %v", ticker, err)
			}
		}

		http.Redirect(w, r, fmt.Sprintf("/watchlist?bulk=added&count=%d", len(parsedTickers)), http.StatusSeeOther)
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

	r.Post("/watchlist/earnings/sync-all", func(w http.ResponseWriter, r *http.Request) {
		if cfg.FMPAPIKey == "" && cfg.AlphaVantageAPIKey == "" {
			http.Redirect(w, r, "/watchlist?bulk=missing_provider", http.StatusSeeOther)
			return
		}

		items, err := watchlistRepo.List(r.Context())
		if err != nil {
			http.Error(w, "failed to load watchlist", http.StatusInternalServerError)
			return
		}

		synced := 0
		failed := 0

		for _, item := range items {
			result := syncTickerEarnings(r, cfg, clients, earningsRepo, item.Ticker)

			if result == "success" || result == "success_no_reactions" || result == "calendar_success" {
				synced++
			} else {
				failed++
			}
		}

		log.Printf("bulk earnings sync completed: synced=%d failed=%d", synced, failed)

		http.Redirect(
			w,
			r,
			fmt.Sprintf("/watchlist?bulk=done&synced=%d&failed=%d", synced, failed),
			http.StatusSeeOther,
		)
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

		result := syncTickerEarnings(r, cfg, clients, earningsRepo, ticker)
		http.Redirect(w, r, "/ticker/"+ticker+"?sync="+result, http.StatusSeeOther)
	})

	addr := ":" + cfg.Port
	log.Printf("server running on http://localhost%s", addr)

	if err := http.ListenAndServe(addr, r); err != nil {
		log.Fatal(err)
	}
}

func syncTickerEarnings(
	r *http.Request,
	cfg config.Config,
	clients earningsClients,
	earningsRepo *earnings.Repository,
	ticker string,
) string {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))

	var events []earnings.Event
	fromCalendar := false

	if cfg.FMPAPIKey != "" {
		fmpEvents, err := clients.fmp.FetchEarnings(r.Context(), ticker)
		if err != nil {
			log.Printf("FMP earnings sync failed for %s: %v", ticker, err)
		} else {
			events = fmpEvents
			log.Printf("FMP earnings sync returned %d events for %s", len(events), ticker)
		}
	}

	if len(events) == 0 && cfg.AlphaVantageAPIKey != "" {
		alphaEvents, err := clients.alpha.FetchEarnings(r.Context(), ticker)
		if err != nil {
			log.Printf("Alpha Vantage earnings sync failed for %s: %v", ticker, err)
		} else {
			events = alphaEvents
			log.Printf("Alpha Vantage earnings sync returned %d events for %s", len(events), ticker)
		}
	}

	if len(events) == 0 && cfg.FMPAPIKey != "" {
		fmpCalendarEvents, err := clients.fmpCalendar.FetchCalendarEarnings(r.Context(), ticker)
		if err != nil {
			log.Printf("FMP calendar sync failed for %s: %v", ticker, err)
		} else {
			events = fmpCalendarEvents
			fromCalendar = len(events) > 0
			log.Printf("FMP calendar sync returned %d events for %s", len(events), ticker)
		}
	}

	if len(events) == 0 && cfg.AlphaVantageAPIKey != "" {
		alphaCalendarEvents, err := clients.alphaCalendar.FetchCalendarEarnings(r.Context(), ticker)
		if err != nil {
			log.Printf("Alpha Vantage calendar sync failed for %s: %v", ticker, err)
		} else {
			events = alphaCalendarEvents
			fromCalendar = len(events) > 0
			log.Printf("Alpha Vantage calendar sync returned %d events for %s", len(events), ticker)
		}
	}

	if len(events) == 0 {
		return "error"
	}

	reactionsCalculated := false

	if !fromCalendar && cfg.TwelveDataAPIKey != "" {
		points, err := clients.prices.FetchDailyPrices(r.Context(), ticker)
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
		return "error"
	}

	if fromCalendar {
		return "calendar_success"
	}

	if reactionsCalculated {
		return "success"
	}

	return "success_no_reactions"
}

package main

import (
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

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
	fmp             *marketdata.FMPEarningsClient
	fmpCalendar     *marketdata.FMPEarningsCalendarClient
	alpha           *marketdata.AlphaVantageEarningsClient
	alphaCalendar   *marketdata.AlphaVantageCalendarClient
	finnhubCalendar *marketdata.FinnhubCalendarClient
	prices          *marketdata.TwelveDataPriceClient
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
		fmp:             marketdata.NewFMPEarningsClient(cfg.FMPAPIKey),
		fmpCalendar:     marketdata.NewFMPEarningsCalendarClient(cfg.FMPAPIKey),
		alpha:           marketdata.NewAlphaVantageEarningsClient(cfg.AlphaVantageAPIKey),
		alphaCalendar:   marketdata.NewAlphaVantageCalendarClient(cfg.AlphaVantageAPIKey),
		finnhubCalendar: marketdata.NewFinnhubCalendarClient(cfg.FinnhubAPIKey),
		prices:          marketdata.NewTwelveDataPriceClient(cfg.TwelveDataAPIKey),
	}

	r := chi.NewRouter()

	r.Handle("/static/*", http.StripPrefix("/static/", http.FileServer(http.Dir("./static"))))

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "ok")
	})

	r.Get("/", func(w http.ResponseWriter, r *http.Request) {
		templates.Layout("Home", nil, "").Render(r.Context(), w)
	})

	r.Get("/portfolio", func(w http.ResponseWriter, r *http.Request) {
		items, err := watchlistRepo.List(r.Context())
		if err != nil {
			http.Error(w, "failed to load watchlist", http.StatusInternalServerError)
			return
		}

		bulkMessage := ""

		switch r.URL.Query().Get("bulk") {
		case "done":
			bulkMessage = fmt.Sprintf("Calendar refresh finished: %s tickers updated.", r.URL.Query().Get("calendar"))
		case "missing_provider":
			bulkMessage = "No calendar provider key found. Add FINNHUB_API_KEY or ALPHA_VANTAGE_API_KEY to .env."
		case "added":
			bulkMessage = fmt.Sprintf("%s tickers added.", r.URL.Query().Get("count"))
		}

		templates.Layout("Portfolio", items, bulkMessage).Render(r.Context(), w)
	})

	r.Get("/calendar", func(w http.ResponseWriter, r *http.Request) {
		now := time.Now()

		pastStart := now.AddDate(0, 0, -60).Format("2006-01-02")
		today := now.Format("2006-01-02")
		upcomingEnd := now.AddDate(0, 6, 0).Format("2006-01-02")

		pastEvents, err := earningsRepo.ListPortfolioEventsDesc(r.Context(), pastStart, today)
		if err != nil {
			http.Error(w, "failed to load past earnings events", http.StatusInternalServerError)
			return
		}

		upcomingEvents, err := earningsRepo.ListPortfolioEventsAsc(r.Context(), today, upcomingEnd)
		if err != nil {
			http.Error(w, "failed to load upcoming earnings events", http.StatusInternalServerError)
			return
		}

		templates.PortfolioCalendarPage(pastEvents, upcomingEvents).Render(r.Context(), w)
	})

	r.Post("/portfolio", func(w http.ResponseWriter, r *http.Request) {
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
				log.Printf("company lookup failed for %s", ticker)
				companyName = ticker
			}

			if strings.TrimSpace(companyName) == "" {
				companyName = ticker
			}

			if err := watchlistRepo.Create(r.Context(), ticker, companyName); err != nil {
				log.Printf("failed to save ticker %s", ticker)
			}
		}

		http.Redirect(w, r, fmt.Sprintf("/portfolio?bulk=added&count=%d", len(parsedTickers)), http.StatusSeeOther)
	})

	r.Post("/portfolio/{id}/delete", func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")

		if err := watchlistRepo.Delete(r.Context(), id); err != nil {
			http.Error(w, "failed to delete ticker", http.StatusInternalServerError)
			return
		}

		http.Redirect(w, r, "/portfolio", http.StatusSeeOther)
	})

	r.Post("/portfolio/clear", func(w http.ResponseWriter, r *http.Request) {
		if err := watchlistRepo.DeleteAll(r.Context()); err != nil {
			http.Error(w, "failed to clear watchlist", http.StatusInternalServerError)
			return
		}

		http.Redirect(w, r, "/portfolio", http.StatusSeeOther)
	})

	r.Post("/portfolio/earnings/sync-all", func(w http.ResponseWriter, r *http.Request) {
		if cfg.FinnhubAPIKey == "" && cfg.AlphaVantageAPIKey == "" {
			http.Redirect(w, r, "/portfolio?bulk=missing_provider", http.StatusSeeOther)
			return
		}

		items, err := watchlistRepo.List(r.Context())
		if err != nil {
			http.Error(w, "failed to load watchlist", http.StatusInternalServerError)
			return
		}

		calendarUpdated := syncPortfolioEarningsCalendar(r, cfg, clients, earningsRepo, items)

		log.Printf("portfolio calendar refresh completed: updated_tickers=%d", calendarUpdated)

		http.Redirect(
			w,
			r,
			fmt.Sprintf("/portfolio?bulk=done&calendar=%d", calendarUpdated),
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
			syncMessage = "Earnings synced. Price reactions could not be calculated."
		case "calendar_success":
			syncMessage = "Earnings calendar event synced."
		case "missing_provider":
			syncMessage = "No earnings provider key found."
		case "error":
			syncMessage = "No earnings history or calendar events were found across providers."
		}

		templates.TickerPage(ticker, events, syncMessage).Render(r.Context(), w)
	})

	r.Post("/ticker/{ticker}/earnings/sync", func(w http.ResponseWriter, r *http.Request) {
		ticker := strings.ToUpper(strings.TrimSpace(chi.URLParam(r, "ticker")))

		if ticker == "" {
			http.Error(w, "ticker is required", http.StatusBadRequest)
			return
		}

		if cfg.FMPAPIKey == "" && cfg.AlphaVantageAPIKey == "" && cfg.FinnhubAPIKey == "" {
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
	events, err := earningsRepo.ListByTicker(r.Context(), ticker)
	if err != nil {
		log.Printf("failed to load existing earnings events for %s", ticker)
		events = []earnings.Event{}
	}
	hadCalendarEvents := false

	if cfg.FMPAPIKey != "" {
		fmpEvents, err := clients.fmp.FetchEarnings(r.Context(), ticker)
		if err != nil {
			log.Printf("FMP earnings sync failed for %s", ticker)
		} else {
			events = appendUniqueEvents(events, fmpEvents)
			log.Printf("FMP earnings sync returned %d events for %s", len(fmpEvents), ticker)
		}
	}

	if !hasReportedEarningsEvents(events) && cfg.AlphaVantageAPIKey != "" {
		alphaEvents, err := clients.alpha.FetchEarnings(r.Context(), ticker)
		if err != nil {
			log.Printf("Alpha Vantage earnings sync failed for %s", ticker)
		} else {
			events = appendUniqueEvents(events, alphaEvents)
			log.Printf("Alpha Vantage earnings sync returned %d events for %s", len(alphaEvents), ticker)
		}
	}

	if cfg.FinnhubAPIKey != "" {
		now := time.Now()
		from := now.AddDate(0, -2, 0).Format("2006-01-02")
		to := now.AddDate(0, 6, 0).Format("2006-01-02")

		finnhubEvents, err := clients.finnhubCalendar.FetchCalendar(r.Context(), from, to)
		if err != nil {
			log.Printf("Finnhub calendar sync failed for %s", ticker)
		} else {
			var filtered []earnings.Event
			for _, event := range finnhubEvents {
				if strings.EqualFold(event.Ticker, ticker) {
					filtered = append(filtered, event)
				}
			}

			before := len(events)
			events = appendUniqueEvents(events, filtered)
			hadCalendarEvents = len(events) > before
			log.Printf("Finnhub calendar sync returned %d events for %s", len(filtered), ticker)
		}
	}

	if !hasReportedEarningsEvents(events) && cfg.AlphaVantageAPIKey != "" {
		alphaCalendarEvents, err := clients.alphaCalendar.FetchCalendarEarnings(r.Context(), ticker)
		if err != nil {
			log.Printf("Alpha Vantage calendar sync failed for %s", ticker)
		} else {
			before := len(events)
			events = appendUniqueEvents(events, alphaCalendarEvents)
			hadCalendarEvents = len(events) > before
			log.Printf("Alpha Vantage calendar sync returned %d events for %s", len(alphaCalendarEvents), ticker)
		}
	}

	if len(events) == 0 && cfg.FMPAPIKey != "" {
		fmpCalendarEvents, err := clients.fmpCalendar.FetchCalendarEarnings(r.Context(), ticker)
		if err != nil {
			log.Printf("FMP calendar sync failed for %s", ticker)
		} else {
			before := len(events)
			events = appendUniqueEvents(events, fmpCalendarEvents)
			hadCalendarEvents = len(events) > before
			log.Printf("FMP calendar sync returned %d events for %s", len(fmpCalendarEvents), ticker)
		}
	}

	events = removeEventsByNote(events, "finnhub earnings history")

	if len(events) == 0 {
		return "error"
	}

	reactionsCalculated := false

	if cfg.TwelveDataAPIKey != "" {
		points, err := clients.prices.FetchDailyPrices(r.Context(), ticker)
		if err != nil {
			log.Printf("Twelve Data price sync failed for %s", ticker)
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
		fillMissingReactions(events)
	}

	events = removeEventsByNote(events, "finnhub earnings history")

	if err := earningsRepo.ReplaceForTicker(r.Context(), ticker, events); err != nil {
		log.Printf("saving earnings events failed for %s", ticker)
		return "error"
	}

	if reactionsCalculated {
		return "success"
	}

	if hadCalendarEvents {
		return "calendar_success"
	}

	return "success_no_reactions"
}

func syncPortfolioEarningsCalendar(
	r *http.Request,
	cfg config.Config,
	clients earningsClients,
	earningsRepo *earnings.Repository,
	items []watchlist.Item,
) int {
	now := time.Now()
	from := now.AddDate(0, 0, -60).Format("2006-01-02")
	to := now.AddDate(0, 6, 0).Format("2006-01-02")

	var calendarEvents []earnings.Event
	var err error

	if cfg.FinnhubAPIKey != "" {
		calendarEvents, err = clients.finnhubCalendar.FetchCalendar(r.Context(), from, to)
		if err != nil {
			log.Printf("Finnhub bulk calendar sync failed")
			calendarEvents = nil
		} else {
			log.Printf("Finnhub bulk calendar returned %d events", len(calendarEvents))
		}
	}

	if len(calendarEvents) == 0 && cfg.AlphaVantageAPIKey != "" {
		calendarEvents, err = clients.alphaCalendar.FetchUpcomingCalendar(r.Context(), "6month")
		if err != nil {
			log.Printf("Alpha Vantage bulk calendar sync failed")
			calendarEvents = nil
		} else {
			log.Printf("Alpha Vantage bulk calendar returned %d events", len(calendarEvents))
		}
	}

	if len(calendarEvents) == 0 {
		return 0
	}

	watchlistTickers := map[string]bool{}
	for _, item := range items {
		watchlistTickers[strings.ToUpper(strings.TrimSpace(item.Ticker))] = true
	}

	eventsByTicker := map[string][]earnings.Event{}

	for _, event := range calendarEvents {
		ticker := strings.ToUpper(strings.TrimSpace(event.Ticker))
		if !watchlistTickers[ticker] {
			continue
		}

		event.Ticker = ticker
		eventsByTicker[ticker] = append(eventsByTicker[ticker], event)
	}

	updatedTickers := 0

	for ticker, newEvents := range eventsByTicker {
		existingEvents, err := earningsRepo.ListByTicker(r.Context(), ticker)
		if err != nil {
			log.Printf("failed to load existing events for %s", ticker)
			continue
		}

		mergedEvents := appendUniqueEvents(existingEvents, newEvents)
		fillMissingReactions(mergedEvents)

		if err := earningsRepo.ReplaceForTicker(r.Context(), ticker, mergedEvents); err != nil {
			log.Printf("failed to save calendar events for %s", ticker)
			continue
		}

		updatedTickers++
	}

	return updatedTickers
}

func removeEventsByNote(events []earnings.Event, noteFragment string) []earnings.Event {
	noteFragment = strings.ToLower(strings.TrimSpace(noteFragment))
	if noteFragment == "" {
		return events
	}

	filtered := make([]earnings.Event, 0, len(events))
	for _, event := range events {
		if strings.Contains(strings.ToLower(event.Notes), noteFragment) {
			continue
		}

		filtered = append(filtered, event)
	}

	return filtered
}
func hasReportedEarningsEvents(events []earnings.Event) bool {
	today := time.Now().Truncate(24 * time.Hour)

	for _, event := range events {
		if strings.Contains(strings.ToLower(event.Notes), "finnhub earnings history") {
			continue
		}

		eventDate, err := time.Parse("2006-01-02", strings.TrimSpace(event.EventDate))
		if err == nil && eventDate.After(today) {
			continue
		}

		actual := strings.ToLower(strings.TrimSpace(event.EPSActual))
		if actual != "" && actual != "n/a" && actual != "pending" {
			return true
		}
	}

	return false
}

func fillMissingReactions(events []earnings.Event) {
	for i := range events {
		if strings.TrimSpace(events[i].ReactionPct) == "" {
			events[i].ReactionPct = "n/a"
		}
		if strings.TrimSpace(events[i].Reaction1DPct) == "" {
			events[i].Reaction1DPct = "n/a"
		}
		if strings.TrimSpace(events[i].Reaction3DPct) == "" {
			events[i].Reaction3DPct = "n/a"
		}
		if strings.TrimSpace(events[i].Reaction1WPct) == "" {
			events[i].Reaction1WPct = "n/a"
		}
	}
}

func appendUniqueEvents(existing []earnings.Event, incoming []earnings.Event) []earnings.Event {
	seen := map[string]int{}

	for i, event := range existing {
		key := eventKey(event)
		if key != "" {
			seen[key] = i
		}
	}

	for _, event := range incoming {
		key := eventKey(event)
		if key == "" {
			continue
		}

		if existingIndex, ok := seen[key]; ok {
			if shouldReplaceEvent(existing[existingIndex], event) {
				existing[existingIndex] = event
			}

			continue
		}

		seen[key] = len(existing)
		existing = append(existing, event)
	}

	return existing
}

func eventKey(event earnings.Event) string {
	ticker := strings.ToUpper(strings.TrimSpace(event.Ticker))
	date := strings.TrimSpace(event.EventDate)

	if ticker == "" || date == "" {
		return ""
	}

	return ticker + "|" + date
}

func shouldReplaceEvent(current earnings.Event, candidate earnings.Event) bool {
	currentActual := strings.ToLower(strings.TrimSpace(current.EPSActual))
	candidateActual := strings.ToLower(strings.TrimSpace(candidate.EPSActual))

	currentIsWeak := currentActual == "" || currentActual == "pending" || currentActual == "n/a"
	candidateIsReal := candidateActual != "" && candidateActual != "pending" && candidateActual != "n/a"

	return currentIsWeak && candidateIsReal
}

package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"insider-earnings-tracker/internal/config"
	"insider-earnings-tracker/internal/database"
	"insider-earnings-tracker/internal/earnings"
	"insider-earnings-tracker/internal/marketdata"
	"insider-earnings-tracker/internal/tickeridentity"
	"insider-earnings-tracker/internal/tickers"
	"insider-earnings-tracker/internal/watchlist"
	"insider-earnings-tracker/templates"

	"github.com/go-chi/chi/v5"
)

type earningsClients struct {
	fmp                   *marketdata.FMPEarningsClient
	fmpCalendar           *marketdata.FMPEarningsCalendarClient
	sentiSensePriceTarget *marketdata.SentiSensePriceTargetClient
	fmpPriceTarget        *marketdata.FMPPriceTargetClient
	finnhubPriceTarget    *marketdata.FinnhubPriceTargetClient
	alphaPriceTarget      *marketdata.AlphaVantagePriceTargetClient
	alpha                 *marketdata.AlphaVantageEarningsClient
	alphaCalendar         *marketdata.AlphaVantageCalendarClient
	finnhubCalendar       *marketdata.FinnhubCalendarClient
	prices                *marketdata.TwelveDataPriceClient
	apiNinjasEarnings     *marketdata.APINinjasEarningsClient
	earningsAPI           *marketdata.EarningsAPIClient
	twelveEarnings        *marketdata.TwelveDataEarningsClient
	securitiesDBInsiders  *marketdata.SecuritiesDBInsiderClient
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
		fmp:                   marketdata.NewFMPEarningsClient(cfg.FMPAPIKey),
		fmpCalendar:           marketdata.NewFMPEarningsCalendarClient(cfg.FMPAPIKey),
		sentiSensePriceTarget: marketdata.NewSentiSensePriceTargetClient(cfg.SentiSenseAPIKey),
		fmpPriceTarget:        marketdata.NewFMPPriceTargetClient(cfg.FMPAPIKey),
		finnhubPriceTarget:    marketdata.NewFinnhubPriceTargetClient(cfg.FinnhubAPIKey),
		alphaPriceTarget:      marketdata.NewAlphaVantagePriceTargetClient(cfg.AlphaVantageAPIKey),
		alpha:                 marketdata.NewAlphaVantageEarningsClient(cfg.AlphaVantageAPIKey),
		alphaCalendar:         marketdata.NewAlphaVantageCalendarClient(cfg.AlphaVantageAPIKey),
		finnhubCalendar:       marketdata.NewFinnhubCalendarClient(cfg.FinnhubAPIKey),
		prices:                marketdata.NewTwelveDataPriceClient(cfg.TwelveDataAPIKey),
		apiNinjasEarnings:     marketdata.NewAPINinjasEarningsClient(cfg.APINinjasAPIKey),
		earningsAPI:           marketdata.NewEarningsAPIClient(cfg.EarningsAPIKey),
		twelveEarnings:        marketdata.NewTwelveDataEarningsClient(cfg.TwelveDataAPIKey),
		securitiesDBInsiders:  marketdata.NewSecuritiesDBInsiderClient(),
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
			total := r.URL.Query().Get("total")
			cal := r.URL.Query().Get("calendar")
			hist := r.URL.Query().Get("history")
			react := r.URL.Query().Get("reactions")
			fail := r.URL.Query().Get("failures")
			bulkMessage = fmt.Sprintf("Portfolio sync finished: %s positions checked, %s upcoming events found, %s history records synced, %s reactions calculated.", total, cal, hist, react)
			if fail != "" && fail != "0" {
				bulkMessage += fmt.Sprintf(" %s tickers had errors.", fail)
			}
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

		totalTickers := len(items)

		calendarUpdated := syncPortfolioEarningsCalendar(r, cfg, clients, earningsRepo, items)

		historyTotal := 0
		reactionTotal := 0
		failures := 0
		historyBatch := 0
		reactionBatch := 0
		maxBatch := 10

		for _, item := range items {
			if historyBatch >= maxBatch {
				break
			}

			ticker := strings.ToUpper(strings.TrimSpace(item.Ticker))
			if ticker == "" {
				continue
			}

			existing, listErr := earningsRepo.ListByTicker(r.Context(), ticker)
			if listErr != nil {
				failures++
				continue
			}

			hasReported := false
			for _, e := range existing {
				d, parseErr := time.Parse("2006-01-02", strings.TrimSpace(e.EventDate))
				if parseErr == nil && !d.After(time.Now().Truncate(24*time.Hour)) {
					hasReported = true
					break
				}
			}

			if !hasReported {
				hCount, hErr := syncTickerHistory(r, db, cfg, clients, earningsRepo, ticker)
				historyBatch++
				if hErr != nil {
					log.Printf("portfolio sync: history failed for %s: %s", ticker, sanitizeLogError(hErr))
					failures++
				} else if hCount > 0 {
					historyTotal += hCount
				}
			}
		}

		for _, item := range items {
			if reactionBatch >= maxBatch {
				break
			}

			ticker := strings.ToUpper(strings.TrimSpace(item.Ticker))
			if ticker == "" {
				continue
			}

			existing, listErr := earningsRepo.ListByTicker(r.Context(), ticker)
			if listErr != nil {
				continue
			}

			hasMissingReactions := false
			for _, e := range existing {
				d, parseErr := time.Parse("2006-01-02", strings.TrimSpace(e.EventDate))
				if parseErr == nil && !d.After(time.Now().Truncate(24*time.Hour)) {
					r1 := strings.TrimSpace(e.Reaction1DPct)
					r3 := strings.TrimSpace(e.Reaction3DPct)
					rw := strings.TrimSpace(e.Reaction1WPct)
					if r1 == "" || r1 == "n/a" || r3 == "" || r3 == "n/a" || rw == "" || rw == "n/a" {
						hasMissingReactions = true
						break
					}
				}
			}

			if hasMissingReactions {
				rCount, rErr := syncTickerReactions(r, db, cfg, clients, earningsRepo, ticker)
				reactionBatch++
				if rErr != nil {
					log.Printf("portfolio sync: reactions failed for %s: %s", ticker, sanitizeLogError(rErr))
					failures++
				} else if rCount > 0 {
					reactionTotal += rCount
				}
			}
		}

		if len(items) > maxBatch {
			log.Printf("portfolio sync: batched %d of %d tickers for history, %d of %d for reactions (max %d per run). Run sync-all again for remaining tickers.",
				historyBatch, len(items), reactionBatch, len(items), maxBatch)
		}

		log.Printf(
			"portfolio sync completed: total=%d calendar_events=%d history_records=%d reaction_updates=%d failures=%d",
			totalTickers, calendarUpdated, historyTotal, reactionTotal, failures,
		)

		http.Redirect(
			w,
			r,
			fmt.Sprintf("/portfolio?bulk=done&total=%d&calendar=%d&history=%d&reactions=%d&failures=%d",
				totalTickers, calendarUpdated, historyTotal, reactionTotal, failures),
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

		resolution, err := ResolveTickerIdentity(r.Context(), db, clients, ticker)
		if err != nil {
			log.Printf("ticker identity resolve failed for %s: %s", ticker, sanitizeLogError(err))
			resolution = fallbackResolution(ticker)
		}

		if _, err := ensureTickerInsiders(r.Context(), db, clients, ticker, resolution); err != nil {
			log.Printf("ticker page insider ensure failed for %s: %s", ticker, sanitizeLogError(err))
		}

		if _, err := ensureTickerAnalystTarget(r.Context(), db, clients, ticker, resolution); err != nil {
			log.Printf("ticker page analyst target ensure failed for %s: %s", ticker, sanitizeLogError(err))
		}

		insiderTransactions := loadRecentInsiders(r, db, ticker, 10)
		insiderCardLabel := resolveInsiderCardLabel(r.Context(), ticker, resolution, insiderTransactions)
		analystTarget, hasAnalystTarget := loadAnalystTarget(r, db, ticker)
		templates.TickerPage(ticker, events, insiderCardLabel, analystTarget, hasAnalystTarget, resolution.Profile, syncMessage).Render(r.Context(), w)
	})

	r.Post("/ticker/{ticker}/earnings/sync", func(w http.ResponseWriter, r *http.Request) {
		ticker := strings.ToUpper(strings.TrimSpace(chi.URLParam(r, "ticker")))
		if ticker == "" {
			http.Error(w, "ticker is required", http.StatusBadRequest)
			return
		}
		calCount, calErr := syncTickerCalendar(r, db, cfg, clients, earningsRepo, ticker)
		if calErr != nil {
			http.Redirect(w, r, "/ticker/"+ticker+"?sync=error", http.StatusSeeOther)
			return
		}
		if calCount == 0 {
			http.Redirect(w, r, "/ticker/"+ticker+"?sync=calendar_empty", http.StatusSeeOther)
			return
		}
		histCount, histErr := syncTickerHistory(r, db, cfg, clients, earningsRepo, ticker)
		if histErr != nil {
			http.Redirect(w, r, "/ticker/"+ticker+"?sync=error", http.StatusSeeOther)
			return
		}
		if histCount == 0 {
			http.Redirect(w, r, "/ticker/"+ticker+"?sync=history_empty", http.StatusSeeOther)
			return
		}
		reactCount, reactErr := syncTickerReactions(r, db, cfg, clients, earningsRepo, ticker)
		if reactErr != nil {
			http.Redirect(w, r, "/ticker/"+ticker+"?sync=error", http.StatusSeeOther)
			return
		}
		if reactCount == 0 {
			http.Redirect(w, r, "/ticker/"+ticker+"?sync=reactions_empty", http.StatusSeeOther)
			return
		}
		http.Redirect(w, r, "/ticker/"+ticker+"?sync=reactions_success", http.StatusSeeOther)
	})

	r.Post("/ticker/{ticker}/earnings/sync-calendar", func(w http.ResponseWriter, r *http.Request) {
		ticker := strings.ToUpper(strings.TrimSpace(chi.URLParam(r, "ticker")))
		if ticker == "" {
			http.Error(w, "ticker is required", http.StatusBadRequest)
			return
		}

		if cfg.FinnhubAPIKey == "" && cfg.AlphaVantageAPIKey == "" && cfg.FMPAPIKey == "" {
			http.Redirect(w, r, "/ticker/"+ticker+"?sync=missing_calendar_provider", http.StatusSeeOther)
			return
		}

		count, err := syncTickerCalendar(r, db, cfg, clients, earningsRepo, ticker)
		if err != nil {
			log.Printf("calendar sync failed for %s", ticker)
			http.Redirect(w, r, "/ticker/"+ticker+"?sync=error", http.StatusSeeOther)
			return
		}

		if count == 0 {
			http.Redirect(w, r, "/ticker/"+ticker+"?sync=calendar_empty", http.StatusSeeOther)
			return
		}

		http.Redirect(w, r, "/ticker/"+ticker+"?sync=calendar_success", http.StatusSeeOther)
	})

	r.Post("/ticker/{ticker}/earnings/sync-history", func(w http.ResponseWriter, r *http.Request) {
		ticker := strings.ToUpper(strings.TrimSpace(chi.URLParam(r, "ticker")))
		if ticker == "" {
			http.Error(w, "ticker is required", http.StatusBadRequest)
			return
		}

		if cfg.FMPAPIKey == "" && cfg.AlphaVantageAPIKey == "" {
			http.Redirect(w, r, "/ticker/"+ticker+"?sync=missing_history_provider", http.StatusSeeOther)
			return
		}

		count, err := syncTickerHistory(r, db, cfg, clients, earningsRepo, ticker)
		if err != nil {
			log.Printf("history sync failed for %s", ticker)
			http.Redirect(w, r, "/ticker/"+ticker+"?sync=error", http.StatusSeeOther)
			return
		}

		if count == 0 {
			http.Redirect(w, r, "/ticker/"+ticker+"?sync=history_empty", http.StatusSeeOther)
			return
		}

		http.Redirect(w, r, "/ticker/"+ticker+"?sync=history_success", http.StatusSeeOther)
	})

	r.Post("/ticker/{ticker}/earnings/sync-reactions", func(w http.ResponseWriter, r *http.Request) {
		ticker := strings.ToUpper(strings.TrimSpace(chi.URLParam(r, "ticker")))
		if ticker == "" {
			http.Error(w, "ticker is required", http.StatusBadRequest)
			return
		}

		if cfg.TwelveDataAPIKey == "" {
			http.Redirect(w, r, "/ticker/"+ticker+"?sync=missing_price_provider", http.StatusSeeOther)
			return
		}

		count, err := syncTickerReactions(r, db, cfg, clients, earningsRepo, ticker)
		if err != nil {
			log.Printf("reaction sync failed for %s", ticker)
			http.Redirect(w, r, "/ticker/"+ticker+"?sync=error", http.StatusSeeOther)
			return
		}

		if count == 0 {
			http.Redirect(w, r, "/ticker/"+ticker+"?sync=reactions_empty", http.StatusSeeOther)
			return
		}

		http.Redirect(w, r, "/ticker/"+ticker+"?sync=reactions_success", http.StatusSeeOther)
	})
	registerInsiderRoutes(r, db, clients)
	registerAnalystRoutes(r, db, clients)

	addr := ":" + cfg.Port
	log.Printf("server running on http://localhost%s", addr)

	if err := http.ListenAndServe(addr, r); err != nil {
		log.Fatal(err)
	}
}

func syncTickerCalendar(
	r *http.Request,
	db *sql.DB,
	cfg config.Config,
	clients earningsClients,
	earningsRepo *earnings.Repository,
	ticker string,
) (int, error) {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))

	resolution, err := ResolveTickerIdentity(r.Context(), db, clients, ticker)
	if err != nil {
		log.Printf("ticker identity resolve failed for %s: %s", ticker, sanitizeLogError(err))
		resolution = fallbackResolution(ticker)
	}

	existingEvents, err := earningsRepo.ListByTicker(r.Context(), ticker)
	if err != nil {
		return 0, err
	}

	existingEvents = removeEventsByNote(existingEvents, "finnhub earnings history")

	calendarEvents := []earnings.Event{}
	now := time.Now()
	from := now.AddDate(0, -2, 0).Format("2006-01-02")
	to := now.AddDate(0, 6, 0).Format("2006-01-02")

	if cfg.FinnhubAPIKey != "" {
		finnhubEvents, err := clients.finnhubCalendar.FetchCalendar(r.Context(), from, to)
		if err != nil {
			log.Printf("Finnhub calendar sync failed for %s", ticker)
		} else {
			filtered := []earnings.Event{}

			candidates := candidateSet(candidateSymbols(resolution, "finnhub", ticker))
			for _, event := range finnhubEvents {
				providerSymbol := strings.ToUpper(strings.TrimSpace(event.Ticker))
				if candidates[providerSymbol] {
					event.Ticker = ticker
					event.Notes = appendProviderSymbolNote(event.Notes, "Finnhub", providerSymbol)
					filtered = append(filtered, event)
				}
			}

			calendarEvents = appendUniqueEvents(calendarEvents, filtered)
			log.Printf("Finnhub calendar sync returned %d events for %s", len(filtered), ticker)
		}
	}

	if cfg.AlphaVantageAPIKey != "" {
		alphaCalendarEvents := []earnings.Event{}
		for _, candidate := range candidateSymbols(resolution, "alpha", ticker) {
			events, err := clients.alphaCalendar.FetchCalendarEarnings(r.Context(), candidate)
			if err != nil {
				log.Printf("provider attempt failed provider=alpha_calendar ticker=%s candidate=%s error=%s", ticker, candidate, sanitizeLogError(err))
				continue
			}
			if len(events) == 0 {
				log.Printf("provider attempt returned no calendar events provider=alpha_calendar ticker=%s candidate=%s", ticker, candidate)
				continue
			}
			alphaCalendarEvents = events
			log.Printf("provider success provider=alpha_calendar ticker=%s candidate=%s events=%d", ticker, candidate, len(events))
			for i := range alphaCalendarEvents {
				alphaCalendarEvents[i].Notes = appendProviderSymbolNote(alphaCalendarEvents[i].Notes, "Alpha Vantage", candidate)
			}
			break
		}
		if len(alphaCalendarEvents) > 0 {
			for i := range alphaCalendarEvents {
				alphaCalendarEvents[i].Ticker = ticker
			}

			calendarEvents = appendUniqueEvents(calendarEvents, alphaCalendarEvents)
			log.Printf("Alpha Vantage calendar sync returned %d events for %s", len(alphaCalendarEvents), ticker)
		}
	}

	if cfg.FMPAPIKey != "" {
		fmpCalendarEvents := []earnings.Event{}
		for _, candidate := range candidateSymbols(resolution, "fmp", ticker) {
			events, err := clients.fmpCalendar.FetchCalendarEarnings(r.Context(), candidate)
			if err != nil {
				log.Printf("provider attempt failed provider=fmp_calendar ticker=%s candidate=%s error=%s", ticker, candidate, sanitizeLogError(err))
				continue
			}
			if len(events) == 0 {
				log.Printf("provider attempt returned no calendar events provider=fmp_calendar ticker=%s candidate=%s", ticker, candidate)
				continue
			}
			fmpCalendarEvents = events
			log.Printf("provider success provider=fmp_calendar ticker=%s candidate=%s events=%d", ticker, candidate, len(events))
			for i := range fmpCalendarEvents {
				fmpCalendarEvents[i].Notes = appendProviderSymbolNote(fmpCalendarEvents[i].Notes, "FMP", candidate)
			}
			break
		}
		if len(fmpCalendarEvents) > 0 {
			for i := range fmpCalendarEvents {
				fmpCalendarEvents[i].Ticker = ticker
			}

			calendarEvents = appendUniqueEvents(calendarEvents, fmpCalendarEvents)
			log.Printf("FMP calendar sync returned %d events for %s", len(fmpCalendarEvents), ticker)
		}
	}

	if len(calendarEvents) == 0 {
		return 0, nil
	}

	mergedEvents := appendUniqueEvents(existingEvents, calendarEvents)
	fillMissingReactions(mergedEvents)

	if err := earningsRepo.ReplaceForTicker(r.Context(), ticker, mergedEvents); err != nil {
		return 0, err
	}

	return len(calendarEvents), nil
}
func syncTickerHistory(
	r *http.Request,
	db *sql.DB,
	cfg config.Config,
	clients earningsClients,
	earningsRepo *earnings.Repository,
	ticker string,
) (int, error) {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))

	resolution, err := ResolveTickerIdentity(r.Context(), db, clients, ticker)
	if err != nil {
		log.Printf("ticker identity resolve failed for %s: %s", ticker, sanitizeLogError(err))
		resolution = fallbackResolution(ticker)
	}

	existingEvents, err := earningsRepo.ListByTicker(r.Context(), ticker)
	if err != nil {
		return 0, err
	}

	existingEvents = removeEventsByNote(existingEvents, "finnhub earnings history")

	historyEvents := []earnings.Event{}

	if cfg.AlphaVantageAPIKey != "" {
		historyEvents = appendUniqueEvents(historyEvents, fetchHistoryProviderEvents(r.Context(), resolution, "alpha", "Alpha Vantage", clients.alpha, ticker))
	}

	if cfg.APINinjasAPIKey != "" {
		historyEvents = appendUniqueEvents(historyEvents, fetchHistoryProviderEvents(r.Context(), resolution, "api_ninjas", "API Ninjas", clients.apiNinjasEarnings, ticker))
	}

	if cfg.FinnhubAPIKey != "" {
		historyEvents = appendUniqueEvents(historyEvents, fetchFinnhubHistoryEvents(r, resolution, clients, ticker))
	}

	if cfg.EarningsAPIKey != "" {
		historyEvents = appendUniqueEvents(historyEvents, fetchHistoryProviderEvents(r.Context(), resolution, "earningsapi", "EarningsAPI", clients.earningsAPI, ticker))
	}

	if cfg.TwelveDataAPIKey != "" {
		historyEvents = appendUniqueEvents(historyEvents, fetchHistoryProviderEvents(r.Context(), resolution, "twelvedata", "Twelve Data", clients.twelveEarnings, ticker))
	}

	if cfg.FMPAPIKey != "" {
		historyEvents = appendUniqueEvents(historyEvents, fetchHistoryProviderEvents(r.Context(), resolution, "fmp", "FMP", clients.fmp, ticker))
	}

	if len(historyEvents) == 0 {
		return 0, nil
	}

	mergedEvents := appendUniqueEvents(existingEvents, historyEvents)
	fillMissingReactions(mergedEvents)

	if err := earningsRepo.ReplaceForTicker(r.Context(), ticker, mergedEvents); err != nil {
		return 0, err
	}

	return len(historyEvents), nil
}

type earningsHistoryClient interface {
	FetchEarnings(ctx context.Context, ticker string) ([]earnings.Event, error)
}

func fetchHistoryProviderEvents(
	ctx context.Context,
	resolution tickeridentity.Resolution,
	provider string,
	displayName string,
	client earningsHistoryClient,
	ticker string,
) []earnings.Event {
	if client == nil {
		return nil
	}

	for _, candidate := range rawFirstCandidateSymbols(resolution, provider, ticker) {
		events, err := client.FetchEarnings(ctx, candidate)
		if err != nil {
			log.Printf("provider attempt failed provider=%s_earnings ticker=%s candidate=%s error=%s", provider, ticker, candidate, sanitizeLogError(err))
			continue
		}

		if len(events) == 0 {
			log.Printf("provider attempt returned no history events provider=%s_earnings ticker=%s candidate=%s", provider, ticker, candidate)
			continue
		}

		for i := range events {
			events[i].Ticker = ticker
			events[i].Notes = appendProviderSymbolNote(events[i].Notes, displayName, candidate)
		}

		log.Printf("provider success provider=%s_earnings ticker=%s candidate=%s events=%d", provider, ticker, candidate, len(events))
		return events
	}

	return nil
}

func fetchFinnhubHistoryEvents(
	r *http.Request,
	resolution tickeridentity.Resolution,
	clients earningsClients,
	ticker string,
) []earnings.Event {
	if clients.finnhubCalendar == nil {
		return nil
	}

	now := time.Now()
	from := now.AddDate(-3, 0, 0).Format("2006-01-02")
	to := now.AddDate(0, 1, 0).Format("2006-01-02")

	events, err := clients.finnhubCalendar.FetchCalendar(r.Context(), from, to)
	if err != nil {
		log.Printf("provider attempt failed provider=finnhub_history ticker=%s error=%s", ticker, sanitizeLogError(err))
		return nil
	}

	candidates := candidateSet(rawFirstCandidateSymbols(resolution, "finnhub", ticker))
	filtered := []earnings.Event{}
	for _, event := range events {
		symbol := strings.ToUpper(strings.TrimSpace(event.Ticker))
		if !candidates[symbol] {
			continue
		}

		event.Ticker = ticker
		event.Notes = appendProviderSymbolNote(event.Notes, "Finnhub", symbol)
		filtered = append(filtered, event)
	}

	log.Printf("provider success provider=finnhub_history ticker=%s events=%d", ticker, len(filtered))
	return filtered
}

func rawFirstCandidateSymbols(resolution tickeridentity.Resolution, provider string, ticker string) []string {
	return uniqueSymbols(append([]string{strings.ToUpper(strings.TrimSpace(ticker))}, candidateSymbols(resolution, provider, ticker)...))
}

func syncTickerReactions(
	r *http.Request,
	db *sql.DB,
	cfg config.Config,
	clients earningsClients,
	earningsRepo *earnings.Repository,
	ticker string,
) (int, error) {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))

	resolution, err := ResolveTickerIdentity(r.Context(), db, clients, ticker)
	if err != nil {
		log.Printf("ticker identity resolve failed for %s: %s", ticker, sanitizeLogError(err))
		resolution = fallbackResolution(ticker)
	}

	events, err := earningsRepo.ListByTicker(r.Context(), ticker)
	if err != nil {
		return 0, err
	}

	events = removeEventsByNote(events, "finnhub earnings history")

	if len(events) == 0 {
		return 0, nil
	}

	var points []marketdata.PricePoint
	var priceSymbol string
	var lastPriceErr error
	for _, candidate := range candidateSymbols(resolution, "twelvedata", ticker) {
		points, err = clients.prices.FetchDailyPrices(r.Context(), candidate)
		if err != nil {
			lastPriceErr = err
			log.Printf("provider attempt failed provider=twelvedata_reactions ticker=%s candidate=%s error=%s", ticker, candidate, sanitizeLogError(err))
			continue
		}
		if len(points) == 0 {
			log.Printf("provider attempt returned no prices provider=twelvedata_reactions ticker=%s candidate=%s", ticker, candidate)
			continue
		}
		priceSymbol = candidate
		break
	}
	if len(points) == 0 {
		if lastPriceErr != nil {
			return 0, lastPriceErr
		}
		return 0, nil
	}

	updated := 0
	today := time.Now().Truncate(24 * time.Hour)

	for i := range events {
		eventDate, err := time.Parse("2006-01-02", strings.TrimSpace(events[i].EventDate))
		if err != nil || eventDate.After(today) {
			continue
		}

		reactions := marketdata.CalculateReactions(points, events[i].EventDate)
		events[i].Reaction1DPct = reactions.OneDay
		events[i].Reaction3DPct = reactions.ThreeDay
		events[i].Reaction1WPct = reactions.OneWeek
		events[i].ReactionPct = reactions.OneDay
		updated++
	}

	stooqPoints, _ := fetchStooqReactionFallback(r.Context(), resolution, ticker)
	if len(stooqPoints) > 0 {
		filled := fillMissingReportedReactionsFromPrices(events, stooqPoints)
		if filled > 0 {
			log.Printf("stooq fallback filled reactions for %d events for %s", filled, ticker)
		}
	}

	fillMissingReactions(events)

	if err := earningsRepo.ReplaceForTicker(r.Context(), ticker, events); err != nil {
		return 0, err
	}

	log.Printf("calculated price reactions for %d reported earnings events for %s provider_symbol=%s", updated, ticker, priceSymbol)

	return updated, nil
}

func hasMissingReportedReactions(events []earnings.Event) bool {
	today := time.Now().Truncate(24 * time.Hour)

	for _, event := range events {
		eventDate, err := time.Parse("2006-01-02", strings.TrimSpace(event.EventDate))
		if err != nil || eventDate.After(today) {
			continue
		}

		if isMissingReaction(event.Reaction1DPct) ||
			isMissingReaction(event.Reaction3DPct) ||
			isMissingReaction(event.Reaction1WPct) {
			return true
		}
	}

	return false
}

func fillMissingReportedReactionsFromPrices(events []earnings.Event, points []marketdata.PricePoint) int {
	filled := 0
	today := time.Now().Truncate(24 * time.Hour)

	for i := range events {
		eventDate, err := time.Parse("2006-01-02", strings.TrimSpace(events[i].EventDate))
		if err != nil || eventDate.After(today) {
			continue
		}

		if !isMissingReaction(events[i].Reaction1DPct) &&
			!isMissingReaction(events[i].Reaction3DPct) &&
			!isMissingReaction(events[i].Reaction1WPct) {
			continue
		}

		reactions := marketdata.CalculateReactions(points, events[i].EventDate)

		rowFilled := false

		if isMissingReaction(events[i].Reaction1DPct) && !isMissingReaction(reactions.OneDay) {
			events[i].Reaction1DPct = reactions.OneDay
			events[i].ReactionPct = reactions.OneDay
			rowFilled = true
		}

		if isMissingReaction(events[i].Reaction3DPct) && !isMissingReaction(reactions.ThreeDay) {
			events[i].Reaction3DPct = reactions.ThreeDay
			rowFilled = true
		}

		if isMissingReaction(events[i].Reaction1WPct) && !isMissingReaction(reactions.OneWeek) {
			events[i].Reaction1WPct = reactions.OneWeek
			rowFilled = true
		}

		if rowFilled {
			filled++
		}
	}

	return filled
}
func fetchStooqReactionFallback(
	ctx context.Context,
	resolution tickeridentity.Resolution,
	ticker string,
) ([]marketdata.PricePoint, string) {
	for _, candidate := range rawFirstCandidateSymbols(resolution, "stooq", ticker) {
		points, err := marketdata.FetchStooqDailyPrices(ctx, candidate)
		if err != nil {
			log.Printf("provider attempt failed provider=stooq_reactions ticker=%s candidate=%s error=%s", ticker, candidate, sanitizeLogError(err))
			continue
		}
		if len(points) == 0 {
			log.Printf("provider attempt returned no prices provider=stooq_reactions ticker=%s candidate=%s", ticker, candidate)
			continue
		}

		log.Printf("provider success provider=stooq_reactions ticker=%s candidate=%s prices=%d", ticker, candidate, len(points))
		return points, candidate
	}

	return nil, ""
}

func isMissingReaction(value string) bool {
	value = strings.TrimSpace(value)
	return value == "" ||
		strings.EqualFold(value, "n/a") ||
		strings.EqualFold(value, "pending")
}
func fetchReactionPricePoints(
	ctx context.Context,
	resolution tickeridentity.Resolution,
	clients earningsClients,
	ticker string,
) ([]marketdata.PricePoint, string, error) {
	var lastErr error

	for _, candidate := range rawFirstCandidateSymbols(resolution, "twelvedata", ticker) {
		points, err := clients.prices.FetchDailyPrices(ctx, candidate)
		if err != nil {
			lastErr = err
			log.Printf("provider attempt failed provider=twelvedata_reactions ticker=%s candidate=%s error=%s", ticker, candidate, sanitizeLogError(err))
			continue
		}
		if len(points) == 0 {
			log.Printf("provider attempt returned no prices provider=twelvedata_reactions ticker=%s candidate=%s", ticker, candidate)
			continue
		}

		log.Printf("provider success provider=twelvedata_reactions ticker=%s candidate=%s prices=%d", ticker, candidate, len(points))
		return points, candidate, nil
	}

	for _, candidate := range rawFirstCandidateSymbols(resolution, "stooq", ticker) {
		points, err := marketdata.FetchStooqDailyPrices(ctx, candidate)
		if err != nil {
			lastErr = err
			log.Printf("provider attempt failed provider=stooq_reactions ticker=%s candidate=%s error=%s", ticker, candidate, sanitizeLogError(err))
			continue
		}
		if len(points) == 0 {
			log.Printf("provider attempt returned no prices provider=stooq_reactions ticker=%s candidate=%s", ticker, candidate)
			continue
		}

		log.Printf("provider success provider=stooq_reactions ticker=%s candidate=%s prices=%d", ticker, candidate, len(points))
		return points, candidate, nil
	}

	if lastErr != nil {
		return nil, "", lastErr
	}

	return nil, "", nil
}
func syncTickerEarnings(
	r *http.Request,
	db *sql.DB,
	cfg config.Config,
	clients earningsClients,
	earningsRepo *earnings.Repository,
	ticker string,
) string {
	calendarCount, calendarErr := syncTickerCalendar(r, db, cfg, clients, earningsRepo, ticker)
	historyCount, historyErr := syncTickerHistory(r, db, cfg, clients, earningsRepo, ticker)
	_, reactionErr := syncTickerReactions(r, db, cfg, clients, earningsRepo, ticker)

	if calendarErr != nil || historyErr != nil || reactionErr != nil {
		return "error"
	}

	if calendarCount == 0 && historyCount == 0 {
		return "error"
	}

	return "success"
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

	calendarEvents := []earnings.Event{}

	if cfg.FinnhubAPIKey != "" {
		finnhubEvents, err := clients.finnhubCalendar.FetchCalendar(r.Context(), from, to)
		if err != nil {
			log.Printf("Finnhub bulk calendar sync failed")
		} else {
			calendarEvents = appendUniqueEvents(calendarEvents, finnhubEvents)
			log.Printf("Finnhub bulk calendar returned %d events", len(finnhubEvents))
		}
	}

	if cfg.AlphaVantageAPIKey != "" {
		alphaEvents, err := clients.alphaCalendar.FetchUpcomingCalendar(r.Context(), "6month")
		if err != nil {
			log.Printf("Alpha Vantage bulk calendar sync failed")
		} else {
			calendarEvents = appendUniqueEvents(calendarEvents, alphaEvents)
			log.Printf("Alpha Vantage bulk calendar returned %d events", len(alphaEvents))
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
		eventsByTicker[ticker] = appendUniqueEvents(eventsByTicker[ticker], []earnings.Event{event})
	}

	updatedTickers := 0

	for ticker, newEvents := range eventsByTicker {
		existingEvents, err := earningsRepo.ListByTicker(r.Context(), ticker)
		if err != nil {
			log.Printf("failed to load existing events for %s", ticker)
			continue
		}

		existingEvents = removeEventsByNote(existingEvents, "finnhub earnings history")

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
				existing[existingIndex] = mergeEventFields(event, existing[existingIndex])
			} else {
				existing[existingIndex] = mergeEventFields(existing[existingIndex], event)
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
	currentRealActual := hasReportedEPSActualValue(current)
	candidateRealActual := hasReportedEPSActualValue(candidate)
	if currentRealActual != candidateRealActual {
		return candidateRealActual
	}

	return earningsHistoryProviderPriority(candidate.Notes) > earningsHistoryProviderPriority(current.Notes)
}

func mergeEventFields(primary earnings.Event, secondary earnings.Event) earnings.Event {
	merged := primary

	if strings.TrimSpace(merged.Quarter) == "" && strings.TrimSpace(secondary.Quarter) != "" {
		merged.Quarter = secondary.Quarter
	}

	if !hasReportedEPSValue(merged.EPSEstimate) && hasReportedEPSValue(secondary.EPSEstimate) {
		merged.EPSEstimate = secondary.EPSEstimate
	}

	if !hasReportedEPSActualValue(merged) && hasReportedEPSActualValue(secondary) {
		merged.EPSActual = secondary.EPSActual
	}

	merged.ReactionPct = preferReactionValue(merged.ReactionPct, secondary.ReactionPct)
	merged.Reaction1DPct = preferReactionValue(merged.Reaction1DPct, secondary.Reaction1DPct)
	merged.Reaction3DPct = preferReactionValue(merged.Reaction3DPct, secondary.Reaction3DPct)
	merged.Reaction1WPct = preferReactionValue(merged.Reaction1WPct, secondary.Reaction1WPct)

	merged.Notes = mergeEventNotes(merged.Notes, secondary.Notes)

	return merged
}

func hasReportedEPSValue(value string) bool {
	value = strings.TrimSpace(value)
	return value != "" &&
		!strings.EqualFold(value, "n/a") &&
		!strings.EqualFold(value, "pending") &&
		!strings.EqualFold(value, "null") &&
		!strings.EqualFold(value, "none") &&
		!isZeroEPSValue(value)
}

func hasReportedEPSActualValue(event earnings.Event) bool {
	value := strings.TrimSpace(event.EPSActual)
	if isZeroEPSValue(value) {
		return epsFieldReportedInNotes(event.Notes, "actual")
	}

	if !hasReportedEPSValue(value) {
		return false
	}

	return true
}

func isZeroEPSValue(value string) bool {
	parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	if err != nil {
		return value == "0" || value == "0.0" || value == "0.00" || value == "+0.00" || value == "-0.00"
	}
	return parsed == 0
}

func epsFieldReportedInNotes(notes string, field string) bool {
	notes = strings.ToLower(strings.TrimSpace(notes))
	field = strings.ToLower(strings.TrimSpace(field))
	return strings.Contains(notes, "eps "+field+" reported")
}

func mergeEventNotes(primary string, secondary string) string {
	primary = strings.TrimSpace(primary)
	secondary = strings.TrimSpace(secondary)

	if secondary == "" {
		return primary
	}
	if primary == "" {
		return secondary
	}
	if strings.Contains(primary, secondary) {
		return primary
	}

	return primary + " | " + secondary
}

func earningsHistoryProviderPriority(notes string) int {
	notes = strings.ToLower(strings.TrimSpace(notes))
	switch {
	case strings.Contains(notes, "earningsapi"):
		return 100
	case strings.Contains(notes, "alpha vantage"):
		return 90
	case strings.Contains(notes, "api ninjas"):
		return 80
	case strings.Contains(notes, "twelve data"):
		return 70
	case strings.Contains(notes, "fmp"):
		return 60
	case strings.Contains(notes, "finnhub"):
		return 10
	default:
		return 0
	}
}

func preferReactionValue(current string, candidate string) string {
	if hasReactionValue(current) {
		return current
	}

	if hasReactionValue(candidate) {
		return candidate
	}

	return current
}

func hasReactionValue(value string) bool {
	value = strings.TrimSpace(value)
	return value != "" &&
		!strings.EqualFold(value, "n/a") &&
		!strings.EqualFold(value, "pending") &&
		!strings.EqualFold(value, "null") &&
		!strings.EqualFold(value, "none")
}

func candidateSet(candidates []string) map[string]bool {
	set := map[string]bool{}
	for _, candidate := range candidates {
		candidate = strings.ToUpper(strings.TrimSpace(candidate))
		if candidate == "" {
			continue
		}
		set[candidate] = true
	}

	return set
}

func appendProviderSymbolNote(notes string, provider string, symbol string) string {
	symbol = strings.TrimSpace(symbol)
	if symbol == "" {
		return notes
	}

	addition := strings.TrimSpace(provider) + " symbol: " + symbol
	if strings.TrimSpace(notes) == "" {
		return addition
	}
	if strings.Contains(notes, addition) {
		return notes
	}

	return notes + " | " + addition
}

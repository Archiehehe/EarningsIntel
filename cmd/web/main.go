package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"insider-earnings-tracker/internal/config"
	"insider-earnings-tracker/internal/database"
	"insider-earnings-tracker/internal/earnings"
	"insider-earnings-tracker/internal/marketdata"
	"insider-earnings-tracker/internal/tickerclass"
	"insider-earnings-tracker/internal/tickeridentity"
	"insider-earnings-tracker/internal/tickers"
	"insider-earnings-tracker/internal/watchlist"
	"insider-earnings-tracker/templates"

	"github.com/go-chi/chi/v5"
)

type earningsClients struct {
	irEarnings            *earnings.IREarningsClient
	nasdaqEarnings        *earnings.NasdaqEarningsClient
	sentiSensePriceTarget *marketdata.SentiSensePriceTargetClient
	fmpCalendar           *marketdata.FMPEarningsCalendarClient
	fmpEarnings           *marketdata.FMPEarningsClient
	fmpPriceTarget        *marketdata.FMPPriceTargetClient
	finnhubPriceTarget    *marketdata.FinnhubPriceTargetClient
	alphaPriceTarget      *marketdata.AlphaVantagePriceTargetClient
	alphaCalendar         *marketdata.AlphaVantageCalendarClient
	alphaEarnings         *marketdata.AlphaVantageEarningsClient
	finnhubCalendar       *marketdata.FinnhubCalendarClient
	prices                *marketdata.TwelveDataPriceClient
	twelveEarnings        *marketdata.TwelveDataEarningsClient
	earningsAPI           *marketdata.EarningsAPIClient
	apiNinjasEarnings     *marketdata.APINinjasEarningsClient
	securitiesDBInsiders  *marketdata.SecuritiesDBInsiderClient
	confirmedCalendar     *earnings.ConfirmedCalendarClient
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

	confirmedClient := earnings.NewConfirmedCalendarClient("EarningsIntelStudentProject/1.0 (earnings calendar confirmation; educational use)")
	confirmedClient.AddParser(earnings.NewMarketWatchCalendarParser(confirmedClient))
	confirmedClient.AddParser(earnings.NewSECConfirmedCalendarParser(confirmedClient))

	clients := earningsClients{
		irEarnings:            earnings.NewIREarningsClient(),
		nasdaqEarnings:        earnings.NewNasdaqEarningsClient(),
		sentiSensePriceTarget: marketdata.NewSentiSensePriceTargetClient(cfg.SentiSenseAPIKey),
		fmpCalendar:           marketdata.NewFMPEarningsCalendarClient(cfg.FMPAPIKey),
		fmpEarnings:           marketdata.NewFMPEarningsClient(cfg.FMPAPIKey),
		fmpPriceTarget:        marketdata.NewFMPPriceTargetClient(cfg.FMPAPIKey),
		finnhubPriceTarget:    marketdata.NewFinnhubPriceTargetClient(cfg.FinnhubAPIKey),
		alphaPriceTarget:      marketdata.NewAlphaVantagePriceTargetClient(cfg.AlphaVantageAPIKey),
		alphaCalendar:         marketdata.NewAlphaVantageCalendarClient(cfg.AlphaVantageAPIKey),
		alphaEarnings:         marketdata.NewAlphaVantageEarningsClient(cfg.AlphaVantageAPIKey),
		finnhubCalendar:       marketdata.NewFinnhubCalendarClient(cfg.FinnhubAPIKey),
		prices:                marketdata.NewTwelveDataPriceClient(cfg.TwelveDataAPIKey),
		twelveEarnings:        marketdata.NewTwelveDataEarningsClient(cfg.TwelveDataAPIKey),
		earningsAPI:           marketdata.NewEarningsAPIClient(cfg.EarningsAPIKey),
		apiNinjasEarnings:     marketdata.NewAPINinjasEarningsClient(cfg.APINinjasAPIKey),
		securitiesDBInsiders:  marketdata.NewSecuritiesDBInsiderClient(),
		confirmedCalendar:     confirmedClient,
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
			operating := r.URL.Query().Get("operating")
			etfSkipped := r.URL.Query().Get("etf_skipped")
			cal := r.URL.Query().Get("calendar")
			fail := r.URL.Query().Get("failures")
			bulkMessage = fmt.Sprintf("Calendar refresh finished: %s positions tracked, %s operating tickers processed, %s ETFs/funds skipped, %s upcoming events found.", total, operating, etfSkipped, cal)
			if fail != "" && fail != "0" {
				bulkMessage += fmt.Sprintf(" %s tickers had errors.", fail)
			}
		case "missing_provider":
			bulkMessage = "No calendar provider key found. Add FINNHUB_API_KEY, FMP_API_KEY, or ALPHA_VANTAGE_API_KEY to .env."
		case "added":
			bulkMessage = fmt.Sprintf("%s tickers added.", r.URL.Query().Get("count"))
		}

		templates.Layout("Portfolio", items, bulkMessage).Render(r.Context(), w)
	})

	r.Get("/calendar", func(w http.ResponseWriter, r *http.Request) {
		now := time.Now()

		pastStart := now.AddDate(0, 0, -60).Format("2006-01-02")
		today := now.Format("2006-01-02")
		upcomingEnd := now.AddDate(0, 0, 90).Format("2006-01-02")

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

		pastEvents = latestPortfolioEventPerTicker(pastEvents)
		upcomingEvents = nextPortfolioEventPerTicker(upcomingEvents)

		tickerSet := map[string]bool{}
		for _, e := range pastEvents {
			r1 := strings.TrimSpace(e.Reaction1DPct)
			r3 := strings.TrimSpace(e.Reaction3DPct)
			rw := strings.TrimSpace(e.Reaction1WPct)
			if (r1 == "" || r1 == "n/a" || r3 == "" || r3 == "n/a" || rw == "" || rw == "n/a") && !tickerSet[e.Ticker] {
				tickerSet[e.Ticker] = true
			}
		}
		if len(tickerSet) > 0 {
			go func() {
				bgCtx := context.Background()
				for t := range tickerSet {
					syncTickerReactions(bgCtx, db, cfg, clients, earningsRepo, t)
				}
			}()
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
		items, err := watchlistRepo.List(r.Context())
		if err != nil {
			http.Error(w, "failed to load watchlist", http.StatusInternalServerError)
			return
		}

		totalTickers := len(items)
		etfsSkipped := 0
		operatingTickers := []watchlist.Item{}

		for _, item := range items {
			if tickerclass.IsKnownETF(item.Ticker) {
				etfsSkipped++
				continue
			}
			operatingTickers = append(operatingTickers, item)
		}

		calendarUpdated := syncPortfolioEarningsCalendar(r, db, cfg, clients, earningsRepo, operatingTickers)

		failures := 0

		log.Printf(
			"portfolio calendar refresh completed: total=%d operating=%d etf_skipped=%d calendar_events=%d failures=%d",
			totalTickers, len(operatingTickers), etfsSkipped, calendarUpdated, failures,
		)

		http.Redirect(
			w,
			r,
			fmt.Sprintf("/portfolio?bulk=done&total=%d&operating=%d&etf_skipped=%d&calendar=%d&history=0&reactions=0&failures=%d",
				totalTickers, len(operatingTickers), etfsSkipped, calendarUpdated, failures),
			http.StatusSeeOther,
		)
	})

	r.Get("/ticker/{ticker}", func(w http.ResponseWriter, r *http.Request) {
		ticker := strings.ToUpper(strings.TrimSpace(chi.URLParam(r, "ticker")))

		if ticker == "" {
			http.Error(w, "ticker is required", http.StatusBadRequest)
			return
		}

		rememberTicker(w, ticker)

		events, err := earningsRepo.ListByTicker(r.Context(), ticker)
		if err != nil {
			http.Error(w, "failed to load earnings events", http.StatusInternalServerError)
			return
		}
		events = limitReportedEvents(events, 12)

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
		case "etf_skipped":
			syncMessage = "ETF/fund earnings sync is not supported."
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
		if tickerclass.IsKnownETF(ticker) {
			http.Redirect(w, r, "/ticker/"+ticker+"?sync=etf_skipped", http.StatusSeeOther)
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
		reactCount, reactErr := syncTickerReactions(r.Context(), db, cfg, clients, earningsRepo, ticker)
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
		if tickerclass.IsKnownETF(ticker) {
			http.Redirect(w, r, "/ticker/"+ticker+"?sync=etf_skipped", http.StatusSeeOther)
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
		if tickerclass.IsKnownETF(ticker) {
			http.Redirect(w, r, "/ticker/"+ticker+"?sync=etf_skipped", http.StatusSeeOther)
			return
		}

		if !hasHistoryProviderConfigured(cfg) {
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
		if tickerclass.IsKnownETF(ticker) {
			http.Redirect(w, r, "/ticker/"+ticker+"?sync=etf_skipped", http.StatusSeeOther)
			return
		}

		if cfg.TwelveDataAPIKey == "" {
			http.Redirect(w, r, "/ticker/"+ticker+"?sync=missing_price_provider", http.StatusSeeOther)
			return
		}

		count, err := syncTickerReactions(r.Context(), db, cfg, clients, earningsRepo, ticker)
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
	registerInsiderRoutes(r, db, watchlistRepo, clients)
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
	from := now.Format("2006-01-02")
	to := now.AddDate(0, 0, 90).Format("2006-01-02")

	if clients.nasdaqEarnings != nil {
		nasdaqEvent := fetchNasdaqTickerCalendarEvent(r.Context(), clients.nasdaqEarnings, ticker)
		nasdaqEvent = displayableUpcomingCalendarEvents(nasdaqEvent, now, 90)
		calendarEvents = appendUniqueEvents(calendarEvents, nasdaqEvent)
		if len(nasdaqEvent) > 0 {
			log.Printf("Nasdaq public earnings page returned %d event for %s", len(nasdaqEvent), ticker)
		}
	}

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

			filtered = displayableUpcomingCalendarEvents(filtered, now, 90)
			calendarEvents = appendUniqueEvents(calendarEvents, filtered)
			log.Printf("Finnhub calendar sync returned %d events for %s", len(filtered), ticker)
		}
	}

	if cfg.FMPAPIKey != "" {
		fmpEvents := fetchTickerCalendarProviderEvents(r.Context(), resolution, "fmp", "FMP", clients.fmpCalendar, ticker)
		fmpEvents = displayableUpcomingCalendarEvents(fmpEvents, now, 90)
		calendarEvents = appendUniqueEvents(calendarEvents, fmpEvents)
		if len(fmpEvents) > 0 {
			log.Printf("FMP calendar sync returned %d events for %s", len(fmpEvents), ticker)
		}
	}

	if cfg.AlphaVantageAPIKey != "" {
		alphaEvents := fetchTickerCalendarProviderEvents(r.Context(), resolution, "alpha", "Alpha Vantage", clients.alphaCalendar, ticker)
		alphaEvents = displayableUpcomingCalendarEvents(alphaEvents, now, 90)
		calendarEvents = appendUniqueEvents(calendarEvents, alphaEvents)
		if len(alphaEvents) > 0 {
			log.Printf("Alpha Vantage calendar sync returned %d events for %s", len(alphaEvents), ticker)
		}
	}

	if len(calendarEvents) == 0 {
		return 0, nil
	}

	calendarEvents = upgradeWithConfirmedCalendar(r.Context(), clients.confirmedCalendar, earningsRepo, calendarEvents)
	mergedEvents := appendUniqueEvents(existingEvents, calendarEvents)
	fillMissingReactions(mergedEvents)

	if err := earningsRepo.ReplaceForTicker(r.Context(), ticker, mergedEvents); err != nil {
		return 0, err
	}

	return len(calendarEvents), nil
}

func fetchNasdaqTickerCalendarEvent(ctx context.Context, client *earnings.NasdaqEarningsClient, ticker string) []earnings.Event {
	if client == nil {
		return nil
	}

	result, err := client.FetchEarnings(ctx, ticker)
	if err != nil {
		log.Printf("provider attempt failed provider=nasdaq_public_parse ticker=%s error=%s", ticker, sanitizeLogError(err))
		return nil
	}
	if !result.Found {
		log.Printf("provider attempt returned no calendar events provider=nasdaq_public_parse ticker=%s", ticker)
		return nil
	}

	event, ok := result.ToEvent()
	if !ok {
		return nil
	}
	event.Ticker = strings.ToUpper(strings.TrimSpace(ticker))

	return []earnings.Event{event}
}

type earningsCalendarClient interface {
	FetchCalendarEarnings(ctx context.Context, ticker string) ([]earnings.Event, error)
}

func fetchTickerCalendarProviderEvents(
	ctx context.Context,
	resolution tickeridentity.Resolution,
	provider string,
	displayName string,
	client earningsCalendarClient,
	ticker string,
) []earnings.Event {
	if client == nil {
		return nil
	}

	for _, candidate := range rawFirstCandidateSymbols(resolution, provider, ticker) {
		events, err := client.FetchCalendarEarnings(ctx, candidate)
		if err != nil {
			log.Printf("provider attempt failed provider=%s_calendar ticker=%s candidate=%s error=%s", provider, ticker, candidate, sanitizeLogError(err))
			continue
		}
		if len(events) == 0 {
			log.Printf("provider attempt returned no calendar events provider=%s_calendar ticker=%s candidate=%s", provider, ticker, candidate)
			continue
		}

		for i := range events {
			events[i].Ticker = ticker
			events[i].Notes = appendProviderSymbolNote(events[i].Notes, displayName, candidate)
		}

		log.Printf("provider success provider=%s_calendar ticker=%s candidate=%s events=%d", provider, ticker, candidate, len(events))
		return events
	}

	return nil
}

func displayableUpcomingCalendarEvents(events []earnings.Event, now time.Time, days int) []earnings.Event {
	start := now.Truncate(24 * time.Hour)
	end := start.AddDate(0, 0, days)
	filtered := make([]earnings.Event, 0, len(events))

	for _, event := range events {
		eventDate, err := time.Parse("2006-01-02", strings.TrimSpace(event.EventDate))
		if err != nil || !eventDate.After(start) {
			continue
		}
		if eventDate.After(end) && !earnings.IsConfirmedUpcomingNotes(event.Notes) {
			continue
		}
		if !earnings.IsDisplayableUpcomingNotes(event.Notes) {
			continue
		}
		filtered = append(filtered, event)
	}

	return filtered
}

type irConfirmationStats struct {
	eligible     int
	cacheSkipped int
	confirmed    int
}

func verifyOfficialCalendarEvents(ctx context.Context, client *earnings.IREarningsClient, earningsRepo *earnings.Repository, resolution tickeridentity.Resolution, events []earnings.Event) []earnings.Event {
	return verifyOfficialCalendarEventsWithProfiles(ctx, client, earningsRepo, events, func(string) (string, string, bool) {
		website := strings.TrimSpace(resolution.Profile.WebsiteURL)
		if website == "" {
			return "", "", false
		}
		return resolution.Profile.CompanyName, website, true
	})
}

func verifyOfficialCalendarEventsWithProfiles(
	ctx context.Context,
	client *earnings.IREarningsClient,
	earningsRepo *earnings.Repository,
	events []earnings.Event,
	profileForTicker func(ticker string) (companyName string, website string, ok bool),
) []earnings.Event {
	if client == nil || earningsRepo == nil || profileForTicker == nil {
		return events
	}

	type irJob struct {
		index       int
		event       earnings.Event
		companyName string
		website     string
	}
	type irResult struct {
		index        int
		event        earnings.Event
		verification earnings.IREarningsVerification
	}

	started := time.Now()
	today := time.Now().Truncate(24 * time.Hour)
	cutoff := today.AddDate(0, 0, 60)
	stats := irConfirmationStats{}
	jobs := []irJob{}

	for i := range events {
		event := events[i]
		if !isEligibleForIRConfirmation(event, today, cutoff) {
			continue
		}
		companyName, website, ok := profileForTicker(event.Ticker)
		if !ok || strings.TrimSpace(website) == "" {
			continue
		}
		stats.eligible++

		cacheEntry, found, err := earningsRepo.GetFreshIRConfirmation(ctx, event.Ticker, event.EventDate, 24*time.Hour)
		if err != nil {
			log.Printf("IR confirmation cache read failed ticker=%s date=%s error=%s", event.Ticker, event.EventDate, sanitizeLogError(err))
		}
		if found {
			if cacheEntry.Confirmed || strings.Contains(strings.ToLower(cacheEntry.Notes), "ir_cache_version=2") {
				stats.cacheSkipped++
				if cacheEntry.Confirmed {
					events[i].Notes = mergeEventNotes(events[i].Notes, cacheEntry.Notes)
					stats.confirmed++
				}
				continue
			}
		}

		jobs = append(jobs, irJob{
			index:       i,
			event:       event,
			companyName: companyName,
			website:     website,
		})
	}

	results := make(chan irResult, len(jobs))
	jobCh := make(chan irJob)
	workerCount := 4
	if len(jobs) < workerCount {
		workerCount = len(jobs)
	}

	var wg sync.WaitGroup
	for worker := 0; worker < workerCount; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for job := range jobCh {
				verification := client.VerifyEarningsDate(
					ctx,
					job.event.Ticker,
					job.companyName,
					job.website,
					job.event.EventDate,
				)
				results <- irResult{index: job.index, event: job.event, verification: verification}
			}
		}()
	}

	go func() {
		for _, job := range jobs {
			jobCh <- job
		}
		close(jobCh)
		wg.Wait()
		close(results)
	}()

	for result := range results {
		verification := result.verification
		if err := earningsRepo.UpsertIRConfirmation(
			ctx,
			result.event.Ticker,
			result.event.EventDate,
			verification.Confirmed,
			verification.SourceURL,
			irCacheNotes(verification),
		); err != nil {
			log.Printf("IR confirmation cache write failed ticker=%s date=%s error=%s", result.event.Ticker, result.event.EventDate, sanitizeLogError(err))
		}
		if verification.Confirmed {
			events[result.index].Notes = mergeEventNotes(events[result.index].Notes, verification.Notes)
			stats.confirmed++
		}
	}

	log.Printf(
		"IR confirmation upgrade completed: eligible=%d skipped_cache=%d confirmed=%d duration=%s",
		stats.eligible,
		stats.cacheSkipped,
		stats.confirmed,
		time.Since(started).Round(time.Millisecond),
	)

	return events
}

func irCacheNotes(verification earnings.IREarningsVerification) string {
	notes := strings.TrimSpace(verification.Notes)
	if notes == "" {
		return "ir_cache_version=2 | official IR date not confirmed"
	}
	if strings.Contains(strings.ToLower(notes), "ir_cache_version=2") {
		return notes
	}
	return notes + " | ir_cache_version=2"
}

func isEligibleForIRConfirmation(event earnings.Event, today time.Time, cutoff time.Time) bool {
	if earnings.UpcomingStatusRank(event.Notes) != 2 {
		return false
	}

	eventDate, err := time.Parse("2006-01-02", strings.TrimSpace(event.EventDate))
	if err != nil {
		return false
	}

	eventDate = eventDate.Truncate(24 * time.Hour)
	return eventDate.After(today) && !eventDate.After(cutoff)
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

	if cfg.EarningsAPIKey != "" {
		historyEvents = appendUniqueEvents(historyEvents, fetchHistoryProviderEvents(r.Context(), resolution, "earningsapi", "EarningsAPI", clients.earningsAPI, ticker))
	}

	if cfg.FMPAPIKey != "" {
		historyEvents = appendUniqueEvents(historyEvents, fetchHistoryProviderEvents(r.Context(), resolution, "fmp", "FMP", clients.fmpEarnings, ticker))
	}

	if cfg.AlphaVantageAPIKey != "" {
		historyEvents = appendUniqueEvents(historyEvents, fetchHistoryProviderEvents(r.Context(), resolution, "alpha", "Alpha Vantage", clients.alphaEarnings, ticker))
	}

	if cfg.TwelveDataAPIKey != "" {
		historyEvents = appendUniqueEvents(historyEvents, fetchHistoryProviderEvents(r.Context(), resolution, "twelvedata", "Twelve Data", clients.twelveEarnings, ticker))
	}

	if cfg.APINinjasAPIKey != "" {
		historyEvents = appendUniqueEvents(historyEvents, fetchHistoryProviderEvents(r.Context(), resolution, "apininjas", "API Ninjas", clients.apiNinjasEarnings, ticker))
	}

	if cfg.FinnhubAPIKey != "" {
		historyEvents = appendUniqueEvents(historyEvents, fetchFinnhubHistoryEvents(r, resolution, clients, ticker))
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
	ctx context.Context,
	db *sql.DB,
	cfg config.Config,
	clients earningsClients,
	earningsRepo *earnings.Repository,
	ticker string,
) (int, error) {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))

	resolution, err := ResolveTickerIdentity(ctx, db, clients, ticker)
	if err != nil {
		log.Printf("ticker identity resolve failed for %s: %s", ticker, sanitizeLogError(err))
		resolution = fallbackResolution(ticker)
	}

	events, err := earningsRepo.ListByTicker(ctx, ticker)
	if err != nil {
		return 0, err
	}

	events = removeEventsByNote(events, "finnhub earnings history")

	if len(events) == 0 {
		return 0, nil
	}

	points, priceSymbol, err := fetchReactionPricePoints(ctx, resolution, clients, ticker)
	if err != nil {
		return 0, err
	}
	if len(points) == 0 {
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

	fillMissingReactions(events)

	if err := earningsRepo.ReplaceForTicker(ctx, ticker, events); err != nil {
		return 0, err
	}

	log.Printf("calculated price reactions for %d reported earnings events for %s provider_symbol=%s", updated, ticker, priceSymbol)

	return updated, nil
}

func nextPortfolioEventPerTicker(events []earnings.PortfolioEvent) []earnings.PortfolioEvent {
	return firstPortfolioEventPerTicker(events)
}

func latestPortfolioEventPerTicker(events []earnings.PortfolioEvent) []earnings.PortfolioEvent {
	return firstPortfolioEventPerTicker(events)
}

func firstPortfolioEventPerTicker(events []earnings.PortfolioEvent) []earnings.PortfolioEvent {
	seen := map[string]bool{}
	result := make([]earnings.PortfolioEvent, 0, len(events))

	for _, event := range events {
		ticker := strings.ToUpper(strings.TrimSpace(event.Ticker))
		if ticker == "" || seen[ticker] {
			continue
		}

		seen[ticker] = true
		result = append(result, event)
	}

	return result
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

func limitReportedEvents(events []earnings.Event, maxReported int) []earnings.Event {
	reported := 0
	out := make([]earnings.Event, 0, len(events))
	for _, e := range events {
		eventDate, err := time.Parse("2006-01-02", strings.TrimSpace(e.EventDate))
		if err == nil && !eventDate.After(time.Now().Truncate(24*time.Hour)) {
			if reported >= maxReported {
				continue
			}
			reported++
		}
		out = append(out, e)
	}
	return out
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
	_, reactionErr := syncTickerReactions(r.Context(), db, cfg, clients, earningsRepo, ticker)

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
	db *sql.DB,
	cfg config.Config,
	clients earningsClients,
	earningsRepo *earnings.Repository,
	items []watchlist.Item,
) int {
	now := time.Now()
	from := now.Format("2006-01-02")
	to := now.AddDate(0, 0, 60).Format("2006-01-02")

	watchlistTickers := map[string]bool{}
	for _, item := range items {
		watchlistTickers[strings.ToUpper(strings.TrimSpace(item.Ticker))] = true
	}

	calendarEvents := []earnings.Event{}
	totalProviderRows := 0

	nasdaqEvents := fetchPortfolioNasdaqCalendarEvents(r.Context(), clients.nasdaqEarnings, items, now)
	calendarEvents = appendUniqueEvents(calendarEvents, nasdaqEvents)
	totalProviderRows += len(nasdaqEvents)
	log.Printf("Nasdaq public earnings pages kept %d portfolio rows", len(nasdaqEvents))

	if cfg.FinnhubAPIKey != "" {
		finnhubEvents, err := clients.finnhubCalendar.FetchCalendar(r.Context(), from, to)
		if err != nil {
			log.Printf("Finnhub bulk calendar sync failed")
		} else {
			filtered := portfolioProviderCalendarEvents(finnhubEvents, watchlistTickers, now)
			calendarEvents = appendUniqueEvents(calendarEvents, filtered)
			totalProviderRows += len(finnhubEvents)
			log.Printf("Finnhub bulk calendar returned %d provider rows, kept %d portfolio rows, discarded %d rows", len(finnhubEvents), len(filtered), len(finnhubEvents)-len(filtered))
		}
	}

	if cfg.FMPAPIKey != "" {
		fmpEvents, err := clients.fmpCalendar.FetchCalendar(r.Context(), from, to)
		if err != nil {
			log.Printf("FMP bulk calendar sync failed: %s", sanitizeLogError(err))
		} else {
			filtered := portfolioProviderCalendarEvents(fmpEvents, watchlistTickers, now)
			calendarEvents = appendUniqueEvents(calendarEvents, filtered)
			totalProviderRows += len(fmpEvents)
			log.Printf("FMP bulk calendar returned %d provider rows, kept %d portfolio rows, discarded %d rows", len(fmpEvents), len(filtered), len(fmpEvents)-len(filtered))
		}
	}

	if cfg.AlphaVantageAPIKey != "" {
		alphaEvents, err := clients.alphaCalendar.FetchUpcomingCalendar(r.Context(), "3month")
		if err != nil {
			log.Printf("Alpha Vantage bulk calendar sync failed: %s", sanitizeLogError(err))
		} else {
			filtered := portfolioProviderCalendarEvents(alphaEvents, watchlistTickers, now)
			calendarEvents = appendUniqueEvents(calendarEvents, filtered)
			totalProviderRows += len(alphaEvents)
			log.Printf("Alpha Vantage bulk calendar returned %d provider rows, kept %d portfolio rows, discarded %d rows", len(alphaEvents), len(filtered), len(alphaEvents)-len(filtered))
		}
	}

	if len(calendarEvents) == 0 {
		log.Printf("portfolio calendar processing complete: %d total provider rows, 0 portfolio tickers updated", totalProviderRows)
		return 0
	}

	calendarEvents = upgradeWithConfirmedCalendar(r.Context(), clients.confirmedCalendar, earningsRepo, calendarEvents)

	eventsByTicker := map[string][]earnings.Event{}

	for _, event := range calendarEvents {
		ticker := strings.ToUpper(strings.TrimSpace(event.Ticker))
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

	log.Printf("portfolio calendar processing complete: %d total provider rows, %d portfolio tickers updated", totalProviderRows, updatedTickers)

	return updatedTickers
}

func portfolioProviderCalendarEvents(events []earnings.Event, watchlistTickers map[string]bool, now time.Time) []earnings.Event {
	filtered := displayableUpcomingCalendarEvents(events, now, 90)
	result := make([]earnings.Event, 0, len(filtered))

	for _, event := range filtered {
		ticker := strings.ToUpper(strings.TrimSpace(event.Ticker))
		if !watchlistTickers[ticker] {
			continue
		}
		event.Ticker = ticker
		result = append(result, event)
	}

	return result
}

type cachedIRProfile struct {
	companyName string
	website     string
}

func loadCachedIRProfiles(ctx context.Context, db *sql.DB, items []watchlist.Item) map[string]cachedIRProfile {
	repo := tickeridentity.NewRepository(db)
	profiles := map[string]cachedIRProfile{}

	for _, item := range items {
		ticker := strings.ToUpper(strings.TrimSpace(item.Ticker))
		if ticker == "" {
			continue
		}

		companyName := strings.TrimSpace(item.CompanyName)
		profile, found, err := repo.GetProfile(ctx, ticker)
		if err != nil {
			log.Printf("IR profile cache lookup failed ticker=%s error=%s", ticker, sanitizeLogError(err))
			continue
		}
		if !found || strings.TrimSpace(profile.WebsiteURL) == "" {
			continue
		}
		if strings.TrimSpace(profile.CompanyName) != "" {
			companyName = profile.CompanyName
		}

		profiles[ticker] = cachedIRProfile{
			companyName: companyName,
			website:     strings.TrimSpace(profile.WebsiteURL),
		}
	}

	return profiles
}

func fetchPortfolioNasdaqCalendarEvents(ctx context.Context, client *earnings.NasdaqEarningsClient, items []watchlist.Item, now time.Time) []earnings.Event {
	if client == nil || len(items) == 0 {
		return nil
	}

	type result struct {
		event earnings.Event
		ok    bool
	}

	jobs := make(chan string)
	results := make(chan result, len(items))
	workerCount := 4
	if len(items) < workerCount {
		workerCount = len(items)
	}

	var wg sync.WaitGroup
	for i := 0; i < workerCount; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ticker := range jobs {
				events := fetchNasdaqTickerCalendarEvent(ctx, client, ticker)
				events = displayableUpcomingCalendarEvents(events, now, 90)
				if len(events) == 0 {
					results <- result{}
					continue
				}
				results <- result{event: events[0], ok: true}
			}
		}()
	}

	go func() {
		for _, item := range items {
			ticker := strings.ToUpper(strings.TrimSpace(item.Ticker))
			if ticker == "" {
				continue
			}
			jobs <- ticker
		}
		close(jobs)
		wg.Wait()
		close(results)
	}()

	out := []earnings.Event{}
	for result := range results {
		if result.ok {
			out = appendUniqueEvents(out, []earnings.Event{result.event})
		}
	}

	return out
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
		key := appendUniqueEventsKey(event)
		if key != "" {
			seen[key] = i
		}
	}

	for _, event := range incoming {
		key := appendUniqueEventsKey(event)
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

func appendUniqueEventsKey(event earnings.Event) string {
	ticker := strings.ToUpper(strings.TrimSpace(event.Ticker))
	date := strings.TrimSpace(event.EventDate)

	if ticker == "" || date == "" {
		return ""
	}

	return ticker + "|" + date
}

func shouldReplaceEvent(current earnings.Event, candidate earnings.Event) bool {
	if isFutureEvent(current.EventDate) || isFutureEvent(candidate.EventDate) {
		currentStatus := earnings.UpcomingStatusRank(current.Notes)
		candidateStatus := earnings.UpcomingStatusRank(candidate.Notes)
		if currentStatus != candidateStatus {
			return candidateStatus > currentStatus
		}
	}

	currentRealActual := hasReportedEPSActualValue(current)
	candidateRealActual := hasReportedEPSActualValue(candidate)
	if currentRealActual != candidateRealActual {
		return candidateRealActual
	}

	return earningsHistoryProviderPriority(candidate.Notes) > earningsHistoryProviderPriority(current.Notes)
}

func isFutureEvent(eventDate string) bool {
	parsed, err := time.Parse("2006-01-02", strings.TrimSpace(eventDate))
	if err != nil {
		return false
	}
	return parsed.After(time.Now().Truncate(24 * time.Hour))
}

func mergeEventFields(primary earnings.Event, secondary earnings.Event) earnings.Event {
	merged := primary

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
	case strings.Contains(notes, "official_ir_parse") || strings.Contains(notes, "confirmed_source=official_company_page"):
		return 120
	case strings.Contains(notes, "nasdaq_public_parse") || strings.Contains(notes, "nasdaq"):
		return 110
	case strings.Contains(notes, "earningsapi"):
		return 100
	case strings.Contains(notes, "finnhub"):
		return 90
	case strings.Contains(notes, "api ninjas"):
		return 80
	case strings.Contains(notes, "twelve data"):
		return 70
	case strings.Contains(notes, "fmp"):
		return 60
	case strings.Contains(notes, "alpha vantage"):
		return 50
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

func upgradeWithConfirmedCalendar(ctx context.Context, client *earnings.ConfirmedCalendarClient, repo *earnings.Repository, events []earnings.Event) []earnings.Event {
	if client == nil || repo == nil {
		return events
	}
	if len(client.Parsers()) == 0 {
		return events
	}

	// Try cache first — results are fresh for 12 hours
	if cached, err := repo.GetFreshConfirmedCache(ctx, 12*time.Hour); err == nil && len(cached) > 0 {
		results := make([]earnings.ConfirmedCalendarResult, 0, len(cached))
		for _, entry := range cached {
			if !entry.Confirmed {
				continue
			}
			parsed, err := time.Parse("2006-01-02", entry.EarningsDate)
			if err != nil {
				continue
			}
			results = append(results, earnings.ConfirmedCalendarResult{
				Symbol:       entry.Symbol,
				EarningsDate: &parsed,
				SourceName:   entry.SourceName,
				SourceURL:    entry.SourceURL,
				Found:        true,
				Confidence:   0.95,
				Notes:        entry.Notes,
			})
		}
		if len(results) > 0 {
			return earnings.UpgradeEventsWithConfirmedCalendar(events, results)
		}
	}

	// Cache miss or empty — fetch from parsers with a tight window
	now := time.Now()
	startDate := now.AddDate(0, 0, -1) // just 1 day back
	endDate := now.AddDate(0, 0, 30)   // 30 days ahead

	confirmedResults := client.FetchAllParsers(ctx, startDate, endDate)
	if len(confirmedResults) == 0 {
		return events
	}

	// Store results in cache for next time
	for _, r := range confirmedResults {
		if r.EarningsDate != nil {
			notes := earnings.ConfirmedCalendarNotes(r.SourceName, r.SourceURL)
			repo.UpsertConfirmedCache(ctx, r.Symbol, r.EarningsDate.Format("2006-01-02"), r.SourceName, r.SourceURL, true, notes)
		}
	}

	return earnings.UpgradeEventsWithConfirmedCalendar(events, confirmedResults)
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

package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"insider-earnings-tracker/internal/insiders"
	"insider-earnings-tracker/internal/marketdata"
	"insider-earnings-tracker/internal/tickerclass"
	"insider-earnings-tracker/internal/tickeridentity"
	"insider-earnings-tracker/internal/watchlist"
	"insider-earnings-tracker/templates"

	"github.com/go-chi/chi/v5"
)

func registerInsiderRoutes(router chi.Router, db *sql.DB, watchlistRepo *watchlist.Repository, clients earningsClients) {
	router.Get("/insiders", func(w http.ResponseWriter, r *http.Request) {
		selectedTicker := preferredTicker(r, r.URL.Query().Get("ticker"))
		notice := strings.TrimSpace(r.URL.Query().Get("notice"))
		if selectedTicker != "" {
			rememberTicker(w, selectedTicker)
		}

		pageData, err := buildInsiderPageData(r.Context(), db, watchlistRepo, clients, selectedTicker, notice)
		if err != nil {
			http.Error(w, "failed to load insider dashboard", http.StatusInternalServerError)
			return
		}

		templates.InsiderPage(pageData).Render(r.Context(), w)
	})

	router.Post("/insiders/sync-all", func(w http.ResponseWriter, r *http.Request) {
		items, err := watchlistRepo.List(r.Context())
		if err != nil {
			http.Error(w, "failed to load watchlist", http.StatusInternalServerError)
			return
		}

		refreshed := 0
		for _, item := range items {
			if tickerclass.IsKnownETF(item.Ticker) {
				continue
			}

			resolution, resolveErr := ResolveTickerIdentity(r.Context(), db, clients, item.Ticker)
			if resolveErr != nil {
				log.Printf("insider dashboard identity resolve failed for %s: %s", item.Ticker, sanitizeLogError(resolveErr))
				resolution = fallbackResolution(item.Ticker)
			}

			if _, err := refreshTickerInsiders(r.Context(), db, clients, item.Ticker, resolution); err != nil {
				log.Printf("insider dashboard refresh failed for %s: %s", item.Ticker, sanitizeLogError(err))
				continue
			}

			refreshed++
		}

		http.Redirect(w, r, fmt.Sprintf("/insiders?notice=%s", url.QueryEscape(fmt.Sprintf("Refreshed insider data for %d tracked ticker%s.", refreshed, pluralize(refreshed)))), http.StatusSeeOther)
	})

	router.Post("/ticker/{ticker}/insiders/sync", func(w http.ResponseWriter, r *http.Request) {
		ticker := strings.ToUpper(strings.TrimSpace(chi.URLParam(r, "ticker")))
		if ticker == "" {
			http.Error(w, "ticker is required", http.StatusBadRequest)
			return
		}

		resolution, resolveErr := ResolveTickerIdentity(r.Context(), db, clients, ticker)
		if resolveErr != nil {
			log.Printf("ticker identity resolve failed for %s: %s", ticker, sanitizeLogError(resolveErr))
			resolution = fallbackResolution(ticker)
		}

		count, err := refreshTickerInsiders(r.Context(), db, clients, ticker, resolution)
		if err != nil {
			log.Printf("insider sync failed for %s: %s", ticker, sanitizeLogError(err))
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

func buildInsiderPageData(
	ctx context.Context,
	db *sql.DB,
	watchlistRepo *watchlist.Repository,
	clients earningsClients,
	selectedTicker string,
	notice string,
) (templates.InsiderPageData, error) {
	insiderRepo := insiders.NewRepository(db)
	items, err := watchlistRepo.List(ctx)
	if err != nil {
		return templates.InsiderPageData{}, err
	}

	summaries := make([]templates.InsiderTickerSummary, 0, len(items))
	for _, item := range items {
		transactions, err := insiderRepo.ListRecentByTicker(ctx, item.Ticker, 12)
		if err != nil {
			log.Printf("failed to load insider transactions for %s: %s", item.Ticker, sanitizeLogError(err))
			continue
		}

		summaries = append(summaries, templates.InsiderTickerSummaryFor(item.Ticker, item.CompanyName, transactions))
	}

	sort.SliceStable(summaries, func(i, j int) bool {
		return insiderSummarySortKey(summaries[i]) < insiderSummarySortKey(summaries[j])
	})

	pageData := templates.InsiderPageData{
		Notice:             notice,
		WatchlistSummaries: summaries,
		PortfolioSummary:   templates.BuildInsiderPortfolioSummary(summaries),
	}

	if selectedTicker != "" {
		resolution, err := ResolveTickerIdentity(ctx, db, clients, selectedTicker)
		if err != nil {
			log.Printf("insider dashboard identity resolve failed for %s: %s", selectedTicker, sanitizeLogError(err))
			resolution = fallbackResolution(selectedTicker)
		}

		if _, err := ensureTickerInsiders(ctx, db, clients, selectedTicker, resolution); err != nil {
			log.Printf("insider dashboard selected refresh failed for %s: %s", selectedTicker, sanitizeLogError(err))
		}

		transactions, err := insiderRepo.ListRecentByTicker(ctx, selectedTicker, 12)
		if err != nil {
			return templates.InsiderPageData{}, err
		}

		companyName := strings.TrimSpace(resolution.Profile.CompanyName)
		if companyName == "" {
			for _, item := range items {
				if strings.EqualFold(strings.TrimSpace(item.Ticker), selectedTicker) {
					companyName = strings.TrimSpace(item.CompanyName)
					break
				}
			}
		}
		if companyName == "" {
			companyName = selectedTicker
		}

		pageData.SelectedTicker = selectedTicker
		pageData.SelectedCompanyName = companyName
		pageData.SelectedTransactions = transactions
		pageData.SelectedSummary = templates.InsiderTickerSummaryFor(selectedTicker, companyName, transactions)
		pageData.HasSelected = true
	}

	return pageData, nil
}

func insiderSummarySortKey(summary templates.InsiderTickerSummary) string {
	score := 2
	switch summary.SignalClass {
	case "insider-signal-bullish":
		score = 0
	case "insider-signal-bearish":
		score = 1
	case "insider-signal-automatic":
		score = 3
	}

	return fmt.Sprintf("%d|%s|%s", score, strings.ToLower(summary.Ticker), strings.ToLower(summary.LatestFilingDate))
}

func pluralize(count int) string {
	if count == 1 {
		return ""
	}
	return "s"
}

func ensureTickerInsiders(
	ctx context.Context,
	db *sql.DB,
	clients earningsClients,
	ticker string,
	resolution tickeridentity.Resolution,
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

	if len(transactions) > 0 && !insiderTransactionsAreStale(transactions, 24*time.Hour) && !resolution.Profile.IsADR && !resolution.Profile.IsForeignIssuer {
		return 0, nil
	}

	return syncTickerInsiders(ctx, clients.securitiesDBInsiders, insiderRepo, ticker, resolution)
}

func refreshTickerInsiders(
	ctx context.Context,
	db *sql.DB,
	clients earningsClients,
	ticker string,
	resolution tickeridentity.Resolution,
) (int, error) {
	insiderRepo := insiders.NewRepository(db)
	return syncTickerInsiders(ctx, clients.securitiesDBInsiders, insiderRepo, ticker, resolution)
}

func syncTickerInsiders(
	ctx context.Context,
	client *marketdata.SecuritiesDBInsiderClient,
	insiderRepo *insiders.Repository,
	ticker string,
	resolution tickeridentity.Resolution,
) (int, error) {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))
	if ticker == "" {
		return 0, fmt.Errorf("ticker is required")
	}
	if client == nil {
		return 0, fmt.Errorf("SecuritiesDB insider client is not configured")
	}

	var lastErr error
	candidates := candidateSymbols(resolution, "securitiesdb", ticker)
	for i, candidate := range candidates {
		transactions, err := client.FetchTransactions(ctx, candidate)
		if err != nil {
			lastErr = err
			log.Printf("provider attempt failed provider=securitiesdb ticker=%s candidate=%s error=%s", ticker, candidate, sanitizeLogError(err))
			continue
		}

		for i := range transactions {
			transactions[i].Ticker = ticker
		}

		if len(transactions) == 0 && i < len(candidates)-1 {
			log.Printf("provider attempt returned no insider rows provider=securitiesdb ticker=%s candidate=%s", ticker, candidate)
			continue
		}

		if err := insiderRepo.ReplaceForTicker(ctx, ticker, transactions); err != nil {
			return 0, err
		}

		if len(transactions) == 0 {
			log.Printf("insider sync saved zero rows ticker=%s provider_symbol=%s", ticker, candidate)
		}

		log.Printf("SecuritiesDB insider sync saved ticker=%s provider_symbol=%s transactions=%d", ticker, candidate, len(transactions))

		return len(transactions), nil
	}

	if lastErr != nil {
		return 0, lastErr
	}

	return 0, nil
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
		log.Printf("failed to load insider transactions for %s: %s", ticker, sanitizeLogError(err))
		return nil
	}

	return transactions
}

func resolveInsiderCardLabel(
	ctx context.Context,
	ticker string,
	resolution tickeridentity.Resolution,
	transactions []insiders.Transaction,
) string {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))

	var nasdaqSummary marketdata.InsiderActivitySummary
	var nasdaqErr error
	nasdaqAvailable := false

	nasdaqCandidates := append([]string{ticker}, candidateSymbols(resolution, "nasdaq", ticker)...)
	seenNasdaqCandidates := map[string]struct{}{}

	for _, candidate := range nasdaqCandidates {
		candidate = strings.ToUpper(strings.TrimSpace(candidate))
		if candidate == "" {
			continue
		}
		if _, seen := seenNasdaqCandidates[candidate]; seen {
			continue
		}
		seenNasdaqCandidates[candidate] = struct{}{}
		summary, err := marketdata.FetchNasdaqInsiderSummary(ctx, candidate)
		if err != nil {
			nasdaqErr = err
			log.Printf("provider attempt failed provider=nasdaq_insider_summary ticker=%s candidate=%s error=%s", ticker, candidate, sanitizeLogError(err))
			continue
		}

		nasdaqSummary = summary
		nasdaqAvailable = summary.Available
		log.Printf(
			"insider card summary ticker=%s source=nasdaq provider_symbol=%s buys=%d sells=%d",
			ticker,
			candidate,
			summary.Buys,
			summary.Sells,
		)
		break
	}

	if nasdaqAvailable {
		return fmt.Sprintf("%d buys / %d sells", nasdaqSummary.Buys, nasdaqSummary.Sells)
	}

	dbBuys, dbSells := insiders.CountBuySell(transactions)
	if len(transactions) > 0 {
		log.Printf(
			"insider card summary ticker=%s source=securitiesdb buys=%d sells=%d transactions=%d",
			ticker,
			dbBuys,
			dbSells,
			len(transactions),
		)
		return fmt.Sprintf("%d buys / %d sells", dbBuys, dbSells)
	}

	if nasdaqErr != nil {
		log.Printf("insider card summary ticker=%s source=none reason=nasdaq_unavailable", ticker)
	} else {
		log.Printf("insider card summary ticker=%s source=none reason=no_data", ticker)
	}

	return "0 buys / 0 sells"
}

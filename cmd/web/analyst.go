package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"insider-earnings-tracker/internal/analyst"
	"insider-earnings-tracker/internal/marketdata"

	"github.com/go-chi/chi/v5"
)

func registerAnalystRoutes(router chi.Router, db *sql.DB, clients earningsClients) {
	analystRepo := analyst.NewRepository(db)

	router.Post("/ticker/{ticker}/analyst-target/sync", func(w http.ResponseWriter, r *http.Request) {
		ticker := strings.ToUpper(strings.TrimSpace(chi.URLParam(r, "ticker")))
		if ticker == "" {
			http.Error(w, "ticker is required", http.StatusBadRequest)
			return
		}

		count, err := syncTickerAnalystTarget(r.Context(), clients, analystRepo, ticker)
		if err != nil {
			log.Printf("analyst target sync failed for %s: %v", ticker, err)
			http.Redirect(w, r, "/ticker/"+ticker+"?sync=analyst_target_error", http.StatusSeeOther)
			return
		}

		if count == 0 {
			http.Redirect(w, r, "/ticker/"+ticker+"?sync=analyst_target_empty", http.StatusSeeOther)
			return
		}

		http.Redirect(w, r, "/ticker/"+ticker+"?sync=analyst_target_success", http.StatusSeeOther)
	})
}

func ensureTickerAnalystTarget(
	ctx context.Context,
	db *sql.DB,
	clients earningsClients,
	ticker string,
) (int, error) {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))
	if ticker == "" {
		return 0, fmt.Errorf("ticker is required")
	}

	analystRepo := analyst.NewRepository(db)
	target, found, err := analystRepo.GetByTicker(ctx, ticker)
	if err != nil {
		return 0, err
	}

	if found && !analystTargetIsStale(target, 24*time.Hour) && target.Consensus > 0 && target.CurrentPrice > 0 {
		return 0, nil
	}

	count, err := syncTickerAnalystTarget(ctx, clients, analystRepo, ticker)
	if err == nil {
		return count, nil
	}

	if found && target.Consensus > 0 && target.CurrentPrice <= 0 {
		backfillCount, backfillErr := backfillAnalystTargetDenominator(ctx, clients, analystRepo, target)
		if backfillErr == nil {
			return backfillCount, nil
		}
		log.Printf("cached analyst target denominator backfill failed for %s: %v", ticker, backfillErr)
	}

	return 0, err
}

func syncTickerAnalystTarget(
	ctx context.Context,
	clients earningsClients,
	analystRepo *analyst.Repository,
	ticker string,
) (int, error) {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))
	if ticker == "" {
		return 0, fmt.Errorf("ticker is required")
	}

	consensus, source, err := fetchAnalystConsensus(ctx, clients, ticker)
	if err != nil {
		return 0, err
	}

	if consensus.Consensus <= 0 {
		return 0, nil
	}

	if consensus.CurrentPrice <= 0 && consensus.UpsidePercent != 0 && consensus.UpsidePercent > -100 {
		consensus.CurrentPrice = consensus.Consensus / (1 + consensus.UpsidePercent/100)
	}

	if consensus.CurrentPrice <= 0 {
		currentPrice, priceErr := fetchAnalystTargetDenominator(ctx, clients, ticker)
		if priceErr == nil && currentPrice > 0 {
			consensus.CurrentPrice = currentPrice
		} else {
			log.Printf("analyst target price denominator unavailable for %s: %v", ticker, priceErr)
		}
	}

	if consensus.CurrentPrice > 0 {
		consensus.UpsidePercent = ((consensus.Consensus - consensus.CurrentPrice) / consensus.CurrentPrice) * 100
	}

	target := analyst.PriceTarget{
		Ticker:        ticker,
		Consensus:     consensus.Consensus,
		CurrentPrice:  consensus.CurrentPrice,
		UpsidePercent: consensus.UpsidePercent,
		Source:        source,
	}

	if err := analystRepo.Upsert(ctx, target); err != nil {
		return 0, err
	}

	log.Printf(
		"analyst target sync saved ticker=%s source=%s consensus=%.2f current_price=%.2f upside_percent=%.1f",
		ticker,
		source,
		consensus.Consensus,
		consensus.CurrentPrice,
		consensus.UpsidePercent,
	)

	return 1, nil
}

func fetchAnalystConsensus(ctx context.Context, clients earningsClients, ticker string) (marketdata.PriceTargetConsensus, string, error) {
	consensus, err := clients.sentiSensePriceTarget.FetchConsensus(ctx, ticker)
	if err == nil && consensus.Consensus > 0 {
		return consensus, "SentiSense Analyst Consensus", nil
	}
	logProviderFailure("SentiSense analyst target", ticker, err, consensus.Consensus)

	consensus, err = clients.fmpPriceTarget.FetchConsensus(ctx, ticker)
	if err == nil && consensus.Consensus > 0 {
		return consensus, "FMP Price Target Consensus", nil
	}
	logProviderFailure("FMP analyst target", ticker, err, consensus.Consensus)

	consensus, err = clients.finnhubPriceTarget.FetchConsensus(ctx, ticker)
	if err == nil && consensus.Consensus > 0 {
		return consensus, "Finnhub Price Target", nil
	}
	logProviderFailure("Finnhub analyst target", ticker, err, consensus.Consensus)

	consensus, err = clients.alphaPriceTarget.FetchConsensus(ctx, ticker)
	if err == nil && consensus.Consensus > 0 {
		return consensus, "Alpha Vantage AnalystTargetPrice", nil
	}
	logProviderFailure("Alpha Vantage analyst target", ticker, err, consensus.Consensus)

	return marketdata.PriceTargetConsensus{}, "", fmt.Errorf("no analyst price target found for %s across providers", ticker)
}

func fetchAnalystTargetDenominator(ctx context.Context, clients earningsClients, ticker string) (float64, error) {
	currentPrice, err := clients.alphaPriceTarget.FetchCurrentPrice(ctx, ticker)
	if err == nil && currentPrice > 0 {
		return currentPrice, nil
	}
	log.Printf("Alpha Vantage quote provider failed for %s: %v", ticker, err)

	currentPrice, err = marketdata.FetchNasdaqCurrentPrice(ctx, ticker)
	if err == nil && currentPrice > 0 {
		return currentPrice, nil
	}
	log.Printf("Nasdaq quote provider failed for %s: %v", ticker, err)

	currentPrice, err = fetchTwelveDataLatestClose(ctx, clients, ticker)
	if err == nil && currentPrice > 0 {
		return currentPrice, nil
	}
	log.Printf("Twelve Data quote provider failed for %s: %v", ticker, err)

	currentPrice, err = marketdata.FetchStooqCurrentPrice(ctx, ticker)
	if err == nil && currentPrice > 0 {
		return currentPrice, nil
	}
	log.Printf("Stooq quote provider failed for %s: %v", ticker, err)

	return 0, fmt.Errorf("no quote denominator found for %s", ticker)
}

func fetchTwelveDataLatestClose(ctx context.Context, clients earningsClients, ticker string) (float64, error) {
	if clients.prices == nil {
		return 0, fmt.Errorf("Twelve Data price client is not configured")
	}

	points, err := clients.prices.FetchDailyPrices(ctx, ticker)
	if err != nil {
		return 0, err
	}

	if len(points) == 0 {
		return 0, fmt.Errorf("Twelve Data returned no prices for %s", ticker)
	}

	latest := points[len(points)-1]
	if latest.Close <= 0 {
		return 0, fmt.Errorf("Twelve Data returned invalid close for %s", ticker)
	}

	return latest.Close, nil
}

func backfillAnalystTargetDenominator(
	ctx context.Context,
	clients earningsClients,
	analystRepo *analyst.Repository,
	target analyst.PriceTarget,
) (int, error) {
	ticker := strings.ToUpper(strings.TrimSpace(target.Ticker))
	if ticker == "" {
		return 0, fmt.Errorf("ticker is required")
	}
	if target.Consensus <= 0 {
		return 0, fmt.Errorf("cached analyst target has no consensus for %s", ticker)
	}

	currentPrice, err := fetchAnalystTargetDenominator(ctx, clients, ticker)
	if err != nil {
		return 0, err
	}

	target.Ticker = ticker
	target.CurrentPrice = currentPrice
	target.UpsidePercent = ((target.Consensus - currentPrice) / currentPrice) * 100

	if err := analystRepo.Upsert(ctx, target); err != nil {
		return 0, err
	}

	log.Printf(
		"analyst target sync saved ticker=%s source=%s consensus=%.2f current_price=%.2f upside_percent=%.1f",
		ticker,
		target.Source,
		target.Consensus,
		target.CurrentPrice,
		target.UpsidePercent,
	)

	return 1, nil
}

func logProviderFailure(provider string, ticker string, err error, consensus float64) {
	if err != nil {
		log.Printf("%s provider failed for %s: %v", provider, ticker, err)
		return
	}

	log.Printf("%s provider returned no usable price target for %s: consensus=%.2f", provider, ticker, consensus)
}

func analystTargetIsStale(target analyst.PriceTarget, maxAge time.Duration) bool {
	updatedAt, ok := parseSQLiteTimestamp(target.UpdatedAt)
	if !ok {
		return true
	}

	return time.Since(updatedAt) > maxAge
}

func parseSQLiteTimestamp(value string) (time.Time, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}, false
	}

	layouts := []string{
		"2006-01-02 15:04:05",
		time.RFC3339,
		time.RFC3339Nano,
	}

	for _, layout := range layouts {
		parsed, err := time.ParseInLocation(layout, value, time.Local)
		if err == nil {
			return parsed, true
		}
	}

	return time.Time{}, false
}

func loadAnalystTarget(r *http.Request, db *sql.DB, ticker string) (analyst.PriceTarget, bool) {
	analystRepo := analyst.NewRepository(db)

	target, found, err := analystRepo.GetByTicker(r.Context(), ticker)
	if err != nil {
		log.Printf("failed to load analyst price target for %s: %v", ticker, err)
		return analyst.PriceTarget{}, false
	}

	return target, found
}

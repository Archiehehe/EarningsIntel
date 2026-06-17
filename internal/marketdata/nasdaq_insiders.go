package marketdata

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type InsiderActivitySummary struct {
	Buys      int
	Sells     int
	Available bool
}

type nasdaqInsiderTradesResponse struct {
	Data struct {
		NumberOfTrades *nasdaqInsiderSummaryTable `json:"numberOfTrades"`
	} `json:"data"`
}

type nasdaqInsiderSummaryTable struct {
	Rows []nasdaqInsiderSummaryRow `json:"rows"`
}

type nasdaqInsiderSummaryRow struct {
	InsiderTrade string `json:"insiderTrade"`
	Months3      string `json:"months3"`
}

func FetchNasdaqInsiderSummary(ctx context.Context, ticker string) (InsiderActivitySummary, error) {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))
	if ticker == "" {
		return InsiderActivitySummary{}, fmt.Errorf("ticker is required")
	}

	endpoint := fmt.Sprintf(
		"https://api.nasdaq.com/api/company/%s/insider-trades?limit=1&type=ALL&sortColumn=lastDate&sortOrder=DESC",
		url.PathEscape(ticker),
	)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return InsiderActivitySummary{}, err
	}
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("Origin", "https://www.nasdaq.com")
	req.Header.Set("Referer", "https://www.nasdaq.com/")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0 Safari/537.36")

	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return InsiderActivitySummary{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return InsiderActivitySummary{}, fmt.Errorf("Nasdaq insider summary request failed: status %d", resp.StatusCode)
	}

	var payload nasdaqInsiderTradesResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return InsiderActivitySummary{}, err
	}

	if payload.Data.NumberOfTrades == nil || len(payload.Data.NumberOfTrades.Rows) == 0 {
		return InsiderActivitySummary{}, fmt.Errorf("Nasdaq insider summary missing numberOfTrades for %s", ticker)
	}

	summary := InsiderActivitySummary{Available: true}
	for _, row := range payload.Data.NumberOfTrades.Rows {
		label := strings.ToLower(strings.TrimSpace(row.InsiderTrade))
		count, ok := parseNasdaqSummaryCount(row.Months3)
		if !ok {
			continue
		}

		switch {
		case strings.Contains(label, "open market buy"):
			summary.Buys = count
		case label == "number of sells" || strings.HasPrefix(label, "number of sell"):
			summary.Sells = count
		}
	}

	return summary, nil
}

func parseNasdaqSummaryCount(value string) (int, bool) {
	value = strings.TrimSpace(value)
	if value == "" || value == "-" {
		return 0, true
	}

	value = strings.ReplaceAll(value, ",", "")
	value = strings.Trim(value, "()")

	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0, false
	}

	return parsed, true
}

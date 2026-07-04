package marketdata

import (
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

func FetchStooqDailyPrices(ctx context.Context, ticker string) ([]PricePoint, error) {
	ticker = strings.ToLower(strings.TrimSpace(ticker))
	if ticker == "" {
		return nil, fmt.Errorf("ticker is required")
	}

	symbols := stooqSymbols(ticker)
	var lastErr error

	for _, symbol := range symbols {
		endpoint := "https://stooq.com/q/d/l/?s=" + url.QueryEscape(symbol) + "&i=d"

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "Mozilla/5.0")

		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			lastErr = err
			continue
		}

		points, err := parseStooqDailyCSV(resp)
		resp.Body.Close()
		if err != nil {
			lastErr = err
			continue
		}
		if len(points) > 0 {
			return points, nil
		}
	}

	if lastErr != nil {
		return nil, lastErr
	}

	return nil, fmt.Errorf("no Stooq prices for %s", ticker)
}

func stooqSymbols(ticker string) []string {
	base := strings.ToLower(strings.TrimSpace(ticker))
	base = strings.ReplaceAll(base, "/", "-")
	base = strings.ReplaceAll(base, ".", "-")

	symbols := []string{base + ".us", base}

	return uniqueStringSlice(symbols)
}

func parseStooqDailyCSV(resp *http.Response) ([]PricePoint, error) {
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("Stooq request failed with status %d", resp.StatusCode)
	}

	bodyBytes, readErr := io.ReadAll(resp.Body)
	if readErr != nil {
		return nil, fmt.Errorf("Stooq response read error: %w", readErr)
	}

	body := string(bodyBytes)
	trimmed := strings.TrimSpace(body)
	if trimmed == "" {
		return nil, fmt.Errorf("Stooq returned empty response")
	}

	firstLine := trimmed
	if idx := strings.IndexByte(trimmed, '\n'); idx >= 0 {
		firstLine = trimmed[:idx]
	}
	firstLine = strings.TrimSpace(firstLine)

	if !strings.HasPrefix(strings.ToLower(firstLine), "date") && !strings.HasPrefix(strings.ToLower(firstLine), "date,") && !strings.HasPrefix(strings.ToLower(firstLine), "\"date\"") {
		if strings.HasPrefix(strings.ToLower(trimmed), "<!doctype") || strings.HasPrefix(strings.ToLower(trimmed), "<html") || strings.HasPrefix(strings.ToLower(trimmed), "<?xml") {
			return nil, fmt.Errorf("Stooq returned HTML/error page instead of CSV (status %d)", resp.StatusCode)
		}
		return nil, fmt.Errorf("Stooq response does not start with expected CSV header")
	}

	reader := csv.NewReader(strings.NewReader(body))
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true

	records, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("Stooq CSV parse error: %s", sanitizeStooqError(err))
	}
	if len(records) < 2 {
		return nil, fmt.Errorf("Stooq returned no data rows")
	}

	header := map[string]int{}
	for i, column := range records[0] {
		header[strings.ToLower(strings.TrimSpace(column))] = i
	}

	dateIndex, hasDate := header["date"]
	closeIndex, hasClose := header["close"]
	if !hasDate || !hasClose {
		return nil, fmt.Errorf("Stooq missing Date/Close columns")
	}

	points := make([]PricePoint, 0, len(records)-1)
	for _, record := range records[1:] {
		if dateIndex >= len(record) || closeIndex >= len(record) {
			continue
		}

		dateText := strings.TrimSpace(record[dateIndex])
		closeText := strings.TrimSpace(record[closeIndex])
		if dateText == "" || closeText == "" || strings.EqualFold(closeText, "null") || strings.EqualFold(closeText, "n/a") {
			continue
		}

		date, err := time.Parse("2006-01-02", dateText)
		if err != nil {
			continue
		}

		closePrice, err := strconv.ParseFloat(closeText, 64)
		if err != nil || closePrice <= 0 {
			continue
		}

		points = append(points, PricePoint{Date: date, Close: closePrice})
	}

	sort.Slice(points, func(i, j int) bool {
		return points[i].Date.Before(points[j].Date)
	})

	return points, nil
}

func sanitizeStooqError(err error) string {
	msg := err.Error()
	if len(msg) > 80 {
		msg = msg[:80] + "..."
	}
	return strings.ReplaceAll(msg, "\n", " ")
}

func uniqueStringSlice(values []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(values))

	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}

	return out
}

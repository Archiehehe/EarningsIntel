package marketdata

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

func FetchAlphaVantageDailyPrices(ctx context.Context, ticker string, apiKey string) ([]PricePoint, error) {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))
	if ticker == "" {
		return nil, fmt.Errorf("ticker is required")
	}
	if apiKey == "" {
		return nil, fmt.Errorf("ALPHA_VANTAGE_API_KEY is missing")
	}

	endpoint := fmt.Sprintf("https://www.alphavantage.co/query?function=TIME_SERIES_DAILY&symbol=%s&outputsize=full&apikey=%s",
		url.QueryEscape(ticker), url.QueryEscape(apiKey))

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("Alpha Vantage request failed with status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, err
	}

	seriesRaw, ok := raw["Time Series (Daily)"]
	if !ok {
		if msg, hasErr := raw["Error Message"]; hasErr {
			var errStr string
			if json.Unmarshal(msg, &errStr) == nil {
				return nil, fmt.Errorf("Alpha Vantage error: %s", errStr)
			}
		}
		if note, hasNote := raw["Note"]; hasNote {
			var noteStr string
			if json.Unmarshal(note, &noteStr) == nil {
				return nil, fmt.Errorf("Alpha Vantage note: %s", noteStr)
			}
		}
		return nil, fmt.Errorf("Alpha Vantage response missing Time Series (Daily) for %s", ticker)
	}

	var dateMap map[string]map[string]string
	if err := json.Unmarshal(seriesRaw, &dateMap); err != nil {
		return nil, err
	}

	points := make([]PricePoint, 0, len(dateMap))
	for dateStr, values := range dateMap {
		date, err := time.Parse("2006-01-02", dateStr)
		if err != nil {
			continue
		}
		closeStr, ok := values["4. close"]
		if !ok || strings.TrimSpace(closeStr) == "" {
			continue
		}
		closePrice, err := strconv.ParseFloat(strings.TrimSpace(closeStr), 64)
		if err != nil || closePrice <= 0 {
			continue
		}
		points = append(points, PricePoint{Date: date, Close: closePrice})
	}

	if len(points) == 0 {
		return nil, fmt.Errorf("Alpha Vantage returned no valid price data for %s", ticker)
	}

	sort.Slice(points, func(i, j int) bool {
		return points[i].Date.Before(points[j].Date)
	})

	return points, nil
}

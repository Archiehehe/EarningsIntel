package marketdata

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type secCompanyTicker struct {
	Ticker string `json:"ticker"`
	Title  string `json:"title"`
}

func LookupCompanyName(ctx context.Context, ticker string) (string, error) {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))
	if ticker == "" {
		return "", fmt.Errorf("ticker is required")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://www.sec.gov/files/company_tickers.json", nil)
	if err != nil {
		return ticker, err
	}

	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "EarningsIntel/1.0 contact@example.com")

	client := &http.Client{
		Timeout: 8 * time.Second,
	}

	resp, err := client.Do(req)
	if err != nil {
		return ticker, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return ticker, fmt.Errorf("lookup failed with status %d", resp.StatusCode)
	}

	var data map[string]secCompanyTicker
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return ticker, err
	}

	for _, company := range data {
		if strings.EqualFold(company.Ticker, ticker) {
			name := strings.TrimSpace(company.Title)
			if name == "" {
				return ticker, nil
			}

			return name, nil
		}
	}

	return ticker, nil
}

package marketdata

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type searchResponse struct {
	Quotes []quoteResult `json:"quotes"`
}

type quoteResult struct {
	Symbol    string `json:"symbol"`
	ShortName string `json:"shortname"`
	LongName  string `json:"longname"`
	QuoteType string `json:"quoteType"`
}

func LookupCompanyName(ctx context.Context, ticker string) (string, error) {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))
	if ticker == "" {
		return "", fmt.Errorf("ticker is required")
	}

	endpoint := "https://query1.finance.yahoo.com/v1/finance/search?q=" +
		url.QueryEscape(ticker) +
		"&quotesCount=6&newsCount=0"

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return ticker, err
	}

	req.Header.Set("User-Agent", "Mozilla/5.0")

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

	var data searchResponse
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return ticker, err
	}

	for _, quote := range data.Quotes {
		if strings.EqualFold(quote.Symbol, ticker) {
			name := strings.TrimSpace(quote.LongName)
			if name == "" {
				name = strings.TrimSpace(quote.ShortName)
			}
			if name != "" {
				return name, nil
			}
		}
	}

	return ticker, nil
}

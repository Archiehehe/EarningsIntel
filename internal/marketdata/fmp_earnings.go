package marketdata

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"insider-earnings-tracker/internal/earnings"
)

type FMPEarningsClient struct {
	apiKey string
	client *http.Client
}

type fmpEarningsRow struct {
	Symbol       string  `json:"symbol"`
	Date         string  `json:"date"`
	Period       string  `json:"period"`
	EPS          float64 `json:"eps"`
	EPSEstimated float64 `json:"epsEstimated"`
	Time         string  `json:"time"`
}

func NewFMPEarningsClient(apiKey string) *FMPEarningsClient {
	return &FMPEarningsClient{
		apiKey: strings.TrimSpace(apiKey),
		client: &http.Client{
			Timeout: 12 * time.Second,
		},
	}
}

func (c *FMPEarningsClient) FetchEarnings(ctx context.Context, ticker string) ([]earnings.Event, error) {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))

	if ticker == "" {
		return nil, fmt.Errorf("ticker is required")
	}

	if c.apiKey == "" {
		return nil, fmt.Errorf("FMP_API_KEY is missing")
	}

	endpoint := "https://financialmodelingprep.com/stable/earnings?symbol=" +
		url.QueryEscape(ticker) +
		"&apikey=" +
		url.QueryEscape(c.apiKey)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("FMP earnings request failed with status %d", resp.StatusCode)
	}

	var rows []fmpEarningsRow
	if err := json.NewDecoder(resp.Body).Decode(&rows); err != nil {
		return nil, err
	}

	limit := len(rows)
	if limit > 8 {
		limit = 8
	}

	events := make([]earnings.Event, 0, limit)

	for _, row := range rows[:limit] {
		event := earnings.Event{
			Ticker:      ticker,
			EventDate:   row.Date,
			Quarter:     row.Period,
			EPSEstimate: fmt.Sprintf("%.2f", row.EPSEstimated),
			EPSActual:   fmt.Sprintf("%.2f", row.EPS),
			ReactionPct: "pending",
			Notes:       "Source: FMP earnings API",
		}

		events = append(events, event)
	}

	return events, nil
}

package marketdata

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"insider-earnings-tracker/internal/earnings"
)

type AlphaVantageEarningsClient struct {
	apiKey string
	client *http.Client
}

type alphaEarningsResponse struct {
	Symbol            string                  `json:"symbol"`
	QuarterlyEarnings []alphaQuarterlyEarning `json:"quarterlyEarnings"`
	Note              string                  `json:"Note"`
	Information       string                  `json:"Information"`
	ErrorMessage      string                  `json:"Error Message"`
}

type alphaQuarterlyEarning struct {
	FiscalDateEnding string `json:"fiscalDateEnding"`
	ReportedDate     string `json:"reportedDate"`
	ReportedEPS      string `json:"reportedEPS"`
	EstimatedEPS     string `json:"estimatedEPS"`
	Surprise         string `json:"surprise"`
	SurprisePct      string `json:"surprisePercentage"`
	ReportTime       string `json:"reportTime"`
}

func NewAlphaVantageEarningsClient(apiKey string) *AlphaVantageEarningsClient {
	return &AlphaVantageEarningsClient{
		apiKey: strings.TrimSpace(apiKey),
		client: &http.Client{
			Timeout: 12 * time.Second,
		},
	}
}

func (c *AlphaVantageEarningsClient) FetchEarnings(ctx context.Context, ticker string) ([]earnings.Event, error) {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))

	if ticker == "" {
		return nil, fmt.Errorf("ticker is required")
	}

	if c.apiKey == "" {
		return nil, fmt.Errorf("ALPHA_VANTAGE_API_KEY is missing")
	}

	endpoint := "https://www.alphavantage.co/query?function=EARNINGS&symbol=" +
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
		return nil, fmt.Errorf("Alpha Vantage earnings request failed with status %d", resp.StatusCode)
	}

	var data alphaEarningsResponse
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return nil, err
	}

	if data.ErrorMessage != "" {
		return nil, fmt.Errorf("Alpha Vantage error: %s", data.ErrorMessage)
	}

	if data.Note != "" {
		return nil, fmt.Errorf("Alpha Vantage note: %s", data.Note)
	}

	if data.Information != "" {
		return nil, fmt.Errorf("Alpha Vantage information: %s", data.Information)
	}

	limit := len(data.QuarterlyEarnings)
	if limit > 8 {
		limit = 8
	}

	events := make([]earnings.Event, 0, limit)

	for _, row := range data.QuarterlyEarnings[:limit] {
		date := strings.TrimSpace(row.ReportedDate)
		if date == "" || strings.EqualFold(date, "none") {
			date = strings.TrimSpace(row.FiscalDateEnding)
		}

		estimate, estimateValid := cleanAlphaEPSValue(row.EstimatedEPS, "estimate", ticker, date)
		actual, actualValid := cleanAlphaEPSValue(row.ReportedEPS, "actual", ticker, date)

		event := earnings.Event{
			Ticker:      ticker,
			EventDate:   date,
			Quarter:     row.FiscalDateEnding,
			EPSEstimate: estimate,
			EPSActual:   actual,
			ReactionPct: "pending",
			Notes:       epsStateNotes("Source: Alpha Vantage EARNINGS API", estimateValid, actualValid),
		}

		events = append(events, event)
	}

	return events, nil
}

func cleanAlphaEPSValue(value string, field string, ticker string, eventDate string) (string, bool) {
	value = strings.TrimSpace(value)

	if value == "" || strings.EqualFold(value, "none") {
		log.Printf("EPS %s treated as missing provider=alpha_earnings ticker=%s date=%s", field, ticker, eventDate)
		return "n/a", false
	}

	return value, true
}

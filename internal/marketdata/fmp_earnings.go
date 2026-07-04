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

	"insider-earnings-tracker/internal/earnings"
)

type FMPEarningsClient struct {
	apiKey string
	client *http.Client
}

type fmpEarningsRow struct {
	Symbol       string           `json:"symbol"`
	Date         string           `json:"date"`
	EPS          fmpOptionalFloat `json:"eps"`
	EPSEstimated fmpOptionalFloat `json:"epsEstimated"`
	Time         string           `json:"time"`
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
	if limit > 12 {
		limit = 12
	}

	events := make([]earnings.Event, 0, limit)

	for _, row := range rows[:limit] {
		event := earnings.Event{
			Ticker:      ticker,
			EventDate:   row.Date,
			EPSEstimate: formatFMPEPS(row.EPSEstimated),
			EPSActual:   formatFMPEPS(row.EPS),
			ReactionPct: "pending",
			Notes:       epsStateNotes("Source: FMP earnings API", row.EPSEstimated.Valid, row.EPS.Valid),
		}

		events = append(events, event)
	}

	return events, nil
}

type fmpOptionalFloat struct {
	Value float64
	Valid bool
}

func (value *fmpOptionalFloat) UnmarshalJSON(data []byte) error {
	raw := strings.TrimSpace(string(data))
	if raw == "" || strings.EqualFold(raw, "null") {
		value.Valid = false
		value.Value = 0
		return nil
	}

	if strings.HasPrefix(raw, `"`) && strings.HasSuffix(raw, `"`) {
		var text string
		if err := json.Unmarshal(data, &text); err != nil {
			return err
		}
		text = strings.TrimSpace(text)
		if text == "" || strings.EqualFold(text, "null") || strings.EqualFold(text, "n/a") || strings.EqualFold(text, "none") {
			value.Valid = false
			value.Value = 0
			return nil
		}
		raw = strings.ReplaceAll(text, ",", "")
	}

	parsed, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return err
	}

	value.Valid = true
	value.Value = parsed
	return nil
}

func formatFMPEPS(value fmpOptionalFloat) string {
	if !value.Valid {
		return "n/a"
	}

	return fmt.Sprintf("%.2f", value.Value)
}

func epsStateNotes(base string, estimateReported bool, actualReported bool) string {
	estimateState := "EPS estimate missing"
	if estimateReported {
		estimateState = "EPS estimate reported"
	}

	actualState := "EPS actual missing"
	if actualReported {
		actualState = "EPS actual reported"
	}

	return strings.TrimSpace(base) + " | " + estimateState + " | " + actualState
}

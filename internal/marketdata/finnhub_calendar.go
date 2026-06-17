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

type FinnhubCalendarClient struct {
	apiKey string
	client *http.Client
}

type finnhubCalendarResponse struct {
	EarningsCalendar []finnhubCalendarRow `json:"earningsCalendar"`
}

type finnhubCalendarRow struct {
	Symbol          string   `json:"symbol"`
	Date            string   `json:"date"`
	Hour            string   `json:"hour"`
	Year            int      `json:"year"`
	Quarter         int      `json:"quarter"`
	EPSEstimate     *float64 `json:"epsEstimate"`
	EPSActual       *float64 `json:"epsActual"`
	RevenueEstimate *float64 `json:"revenueEstimate"`
	RevenueActual   *float64 `json:"revenueActual"`
}

func NewFinnhubCalendarClient(apiKey string) *FinnhubCalendarClient {
	return &FinnhubCalendarClient{
		apiKey: strings.TrimSpace(apiKey),
		client: &http.Client{
			Timeout: 20 * time.Second,
		},
	}
}

func (c *FinnhubCalendarClient) FetchCalendar(ctx context.Context, from string, to string) ([]earnings.Event, error) {
	if c.apiKey == "" {
		return nil, fmt.Errorf("FINNHUB_API_KEY is missing")
	}

	values := url.Values{}
	values.Set("from", from)
	values.Set("to", to)
	values.Set("token", c.apiKey)

	endpoint := "https://finnhub.io/api/v1/calendar/earnings?" + values.Encode()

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
		return nil, fmt.Errorf("Finnhub earnings calendar request failed with status %d", resp.StatusCode)
	}

	var data finnhubCalendarResponse
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return nil, err
	}

	events := make([]earnings.Event, 0, len(data.EarningsCalendar))

	for _, row := range data.EarningsCalendar {
		ticker := strings.ToUpper(strings.TrimSpace(row.Symbol))
		eventDate := strings.TrimSpace(row.Date)

		if ticker == "" || eventDate == "" {
			continue
		}

		quarter := "upcoming"
		if row.Year != 0 && row.Quarter != 0 {
			quarter = fmt.Sprintf("%d Q%d", row.Year, row.Quarter)
		}

		estimate := formatNullableFloat(row.EPSEstimate)
		actual := formatNullableFloat(row.EPSActual)
		estimateReported := row.EPSEstimate != nil
		actualReported := row.EPSActual != nil

		if estimate == "" {
			log.Printf("EPS estimate treated as missing provider=finnhub_calendar ticker=%s date=%s", ticker, eventDate)
			estimate = "n/a"
		}

		if actual == "" {
			log.Printf("EPS actual treated as missing provider=finnhub_calendar ticker=%s date=%s", ticker, eventDate)
			actual = "n/a"
		}

		note := "Finnhub earnings calendar"
		if strings.TrimSpace(row.Hour) != "" {
			note = note + " - " + strings.TrimSpace(row.Hour)
		}
		note = epsStateNotes(note, estimateReported, actualReported)

		events = append(events, earnings.Event{
			Ticker:        ticker,
			EventDate:     eventDate,
			Quarter:       quarter,
			EPSEstimate:   estimate,
			EPSActual:     actual,
			ReactionPct:   "n/a",
			Reaction1DPct: "n/a",
			Reaction3DPct: "n/a",
			Reaction1WPct: "n/a",
			Notes:         note,
		})
	}

	return events, nil
}

func formatNullableFloat(value *float64) string {
	if value == nil {
		return ""
	}

	return fmt.Sprintf("%.2f", *value)
}

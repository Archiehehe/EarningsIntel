package marketdata

import (
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"insider-earnings-tracker/internal/earnings"
)

type AlphaVantageCalendarClient struct {
	apiKey string
	client *http.Client
}

func NewAlphaVantageCalendarClient(apiKey string) *AlphaVantageCalendarClient {
	return &AlphaVantageCalendarClient{
		apiKey: strings.TrimSpace(apiKey),
		client: &http.Client{
			Timeout: 12 * time.Second,
		},
	}
}

func (c *AlphaVantageCalendarClient) FetchCalendarEarnings(ctx context.Context, ticker string) ([]earnings.Event, error) {
	return c.fetchCalendar(ctx, strings.ToUpper(strings.TrimSpace(ticker)), "12month")
}

func (c *AlphaVantageCalendarClient) FetchUpcomingCalendar(ctx context.Context, horizon string) ([]earnings.Event, error) {
	horizon = strings.TrimSpace(horizon)
	if horizon == "" {
		horizon = "6month"
	}

	return c.fetchCalendar(ctx, "", horizon)
}

func (c *AlphaVantageCalendarClient) fetchCalendar(ctx context.Context, ticker string, horizon string) ([]earnings.Event, error) {
	if c.apiKey == "" {
		return nil, fmt.Errorf("ALPHA_VANTAGE_API_KEY is missing")
	}

	values := url.Values{}
	values.Set("function", "EARNINGS_CALENDAR")
	values.Set("horizon", horizon)
	values.Set("apikey", c.apiKey)

	if ticker != "" {
		values.Set("symbol", ticker)
	}

	endpoint := "https://www.alphavantage.co/query?" + values.Encode()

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
		return nil, fmt.Errorf("Alpha Vantage earnings calendar request failed with status %d", resp.StatusCode)
	}

	reader := csv.NewReader(resp.Body)
	reader.FieldsPerRecord = -1

	header, err := reader.Read()
	if err != nil {
		return nil, err
	}

	index := map[string]int{}
	for i, column := range header {
		index[strings.ToLower(strings.TrimSpace(column))] = i
	}

	var events []earnings.Event

	for {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}

		if err != nil {
			return nil, err
		}

		symbol := strings.ToUpper(csvValue(record, index, "symbol"))
		if symbol == "" {
			continue
		}

		if ticker != "" && symbol != ticker {
			continue
		}

		eventDate := csvValue(record, index, "reportdate")
		if eventDate == "" {
			continue
		}

		estimate := csvValue(record, index, "estimate")
		estimateReported := estimate != ""
		if estimate == "" {
			estimate = "n/a"
		}

		events = append(events, earnings.Event{
			Ticker:        symbol,
			EventDate:     eventDate,
			EPSEstimate:   estimate,
			EPSActual:     "n/a",
			ReactionPct:   "n/a",
			Reaction1DPct: "n/a",
			Reaction3DPct: "n/a",
			Reaction1WPct: "n/a",
			Notes:         epsStateNotes("Upcoming: Alpha Vantage calendar | source_confidence=estimated", estimateReported, false),
		})
	}

	return events, nil
}

func csvValue(record []string, index map[string]int, key string) string {
	i, ok := index[strings.ToLower(key)]
	if !ok || i < 0 || i >= len(record) {
		return ""
	}

	value := strings.TrimSpace(record[i])
	if value == "None" || value == "null" {
		return ""
	}

	return value
}

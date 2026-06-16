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
	ticker = strings.ToUpper(strings.TrimSpace(ticker))

	if ticker == "" {
		return nil, fmt.Errorf("ticker is required")
	}

	if c.apiKey == "" {
		return nil, fmt.Errorf("ALPHA_VANTAGE_API_KEY is missing")
	}

	endpoint := "https://www.alphavantage.co/query?function=EARNINGS_CALENDAR&symbol=" +
		url.QueryEscape(ticker) +
		"&horizon=12month&apikey=" +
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
		if symbol != ticker {
			continue
		}

		eventDate := csvValue(record, index, "reportdate")
		if eventDate == "" {
			eventDate = csvValue(record, index, "reportdate")
		}

		if eventDate == "" {
			continue
		}

		quarter := csvValue(record, index, "fiscaldateending")
		if quarter == "" {
			quarter = "upcoming"
		}

		estimate := csvValue(record, index, "estimate")
		if estimate == "" {
			estimate = "n/a"
		}

		events = append(events, earnings.Event{
			Ticker:        ticker,
			EventDate:     eventDate,
			Quarter:       quarter,
			EPSEstimate:   estimate,
			EPSActual:     "pending",
			ReactionPct:   "n/a",
			Reaction1DPct: "n/a",
			Reaction3DPct: "n/a",
			Reaction1WPct: "n/a",
			Notes:         "Upcoming: Alpha Vantage calendar",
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

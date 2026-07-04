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

type FMPEarningsCalendarClient struct {
	apiKey string
	client *http.Client
}

func NewFMPEarningsCalendarClient(apiKey string) *FMPEarningsCalendarClient {
	return &FMPEarningsCalendarClient{
		apiKey: strings.TrimSpace(apiKey),
		client: &http.Client{
			Timeout: 12 * time.Second,
		},
	}
}

func (c *FMPEarningsCalendarClient) FetchCalendarEarnings(ctx context.Context, ticker string) ([]earnings.Event, error) {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))
	if ticker == "" {
		return nil, fmt.Errorf("ticker is required")
	}

	from := time.Now().Format("2006-01-02")
	to := time.Now().AddDate(0, 0, 60).Format("2006-01-02")

	return c.fetchCalendar(ctx, ticker, from, to)
}

func (c *FMPEarningsCalendarClient) FetchCalendar(ctx context.Context, from string, to string) ([]earnings.Event, error) {
	return c.fetchCalendar(ctx, "", from, to)
}

func (c *FMPEarningsCalendarClient) fetchCalendar(ctx context.Context, ticker string, from string, to string) ([]earnings.Event, error) {
	if c.apiKey == "" {
		return nil, fmt.Errorf("FMP_API_KEY is missing")
	}

	ticker = strings.ToUpper(strings.TrimSpace(ticker))
	if strings.TrimSpace(from) == "" {
		from = time.Now().Format("2006-01-02")
	}
	if strings.TrimSpace(to) == "" {
		to = time.Now().AddDate(0, 0, 60).Format("2006-01-02")
	}

	endpoint := "https://financialmodelingprep.com/stable/earnings-calendar?apikey=" +
		url.QueryEscape(c.apiKey) +
		"&from=" +
		url.QueryEscape(from) +
		"&to=" +
		url.QueryEscape(to)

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
		return nil, fmt.Errorf("FMP earnings calendar request failed with status %d", resp.StatusCode)
	}

	var rows []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&rows); err != nil {
		return nil, err
	}

	var events []earnings.Event

	for _, row := range rows {
		symbol := strings.ToUpper(firstMapString(row, "symbol", "ticker"))
		if ticker != "" && symbol != ticker {
			continue
		}
		if symbol == "" {
			continue
		}

		eventDate := firstMapString(row, "date", "reportDate")
		if eventDate == "" {
			continue
		}

		epsEstimate := firstMapString(row, "epsEstimated", "eps_estimated", "estimatedEPS", "epsEstimate")
		epsActual := firstMapString(row, "eps", "epsActual", "eps_actual")
		estimateReported := epsEstimate != ""
		actualReported := epsActual != ""

		if epsEstimate == "" {
			epsEstimate = "n/a"
		}

		if epsActual == "" {
			epsActual = "n/a"
		}

		events = append(events, earnings.Event{
			Ticker:        symbol,
			EventDate:     eventDate,
			EPSEstimate:   epsEstimate,
			EPSActual:     epsActual,
			ReactionPct:   "n/a",
			Reaction1DPct: "n/a",
			Reaction3DPct: "n/a",
			Reaction1WPct: "n/a",
			Notes:         epsStateNotes("Upcoming: FMP earnings calendar | source_confidence=estimated", estimateReported, actualReported),
		})
	}

	return events, nil
}

func firstMapString(row map[string]any, keys ...string) string {
	for _, key := range keys {
		value, ok := row[key]
		if !ok || value == nil {
			continue
		}

		switch v := value.(type) {
		case string:
			v = strings.TrimSpace(v)
			if v != "" {
				return v
			}
		case float64:
			return fmt.Sprintf("%.2f", v)
		case int:
			return fmt.Sprintf("%d", v)
		}
	}

	return ""
}

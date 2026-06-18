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

type APINinjasEarningsClient struct {
	apiKey string
	client *http.Client
}

func NewAPINinjasEarningsClient(apiKey string) *APINinjasEarningsClient {
	return &APINinjasEarningsClient{
		apiKey: strings.TrimSpace(apiKey),
		client: &http.Client{Timeout: 15 * time.Second},
	}
}

func (c *APINinjasEarningsClient) FetchEarnings(ctx context.Context, ticker string) ([]earnings.Event, error) {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))
	if ticker == "" {
		return nil, fmt.Errorf("ticker is required")
	}
	if c.apiKey == "" {
		return nil, fmt.Errorf("API_NINJAS_API_KEY is missing")
	}

	endpoint := "https://api.api-ninjas.com/v1/earningscalendar?ticker=" + url.QueryEscape(ticker)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Api-Key", c.apiKey)
	req.Header.Set("Accept", "application/json")

	return fetchFlexibleEarningsJSON(c.client, req, "API Ninjas", ticker)
}

type EarningsAPIClient struct {
	apiKey string
	client *http.Client
}

func NewEarningsAPIClient(apiKey string) *EarningsAPIClient {
	return &EarningsAPIClient{
		apiKey: strings.TrimSpace(apiKey),
		client: &http.Client{Timeout: 15 * time.Second},
	}
}

func (c *EarningsAPIClient) FetchEarnings(ctx context.Context, ticker string) ([]earnings.Event, error) {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))
	if ticker == "" {
		return nil, fmt.Errorf("ticker is required")
	}
	if c.apiKey == "" {
		return nil, fmt.Errorf("EARNINGS_API_KEY is missing")
	}

	values := url.Values{}
	values.Set("symbol", ticker)
	values.Set("apikey", c.apiKey)

	endpoint := "https://api.earningsapi.com/v1/earnings?" + values.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")

	return fetchFlexibleEarningsJSON(c.client, req, "EarningsAPI", ticker)
}

type TwelveDataEarningsClient struct {
	apiKey string
	client *http.Client
}

func NewTwelveDataEarningsClient(apiKey string) *TwelveDataEarningsClient {
	return &TwelveDataEarningsClient{
		apiKey: strings.TrimSpace(apiKey),
		client: &http.Client{Timeout: 15 * time.Second},
	}
}

func (c *TwelveDataEarningsClient) FetchEarnings(ctx context.Context, ticker string) ([]earnings.Event, error) {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))
	if ticker == "" {
		return nil, fmt.Errorf("ticker is required")
	}
	if c.apiKey == "" {
		return nil, fmt.Errorf("TWELVE_DATA_API_KEY is missing")
	}

	values := url.Values{}
	values.Set("symbol", ticker)
	values.Set("apikey", c.apiKey)

	endpoint := "https://api.twelvedata.com/earnings?" + values.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")

	return fetchFlexibleEarningsJSON(c.client, req, "Twelve Data", ticker)
}

func fetchFlexibleEarningsJSON(client *http.Client, req *http.Request, provider string, ticker string) ([]earnings.Event, error) {
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("%s earnings request failed with status %d", provider, resp.StatusCode)
	}

	var payload any
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}

	events := parseFlexibleEarningsPayload(provider, ticker, payload)
	if len(events) == 0 {
		return nil, fmt.Errorf("%s returned no usable earnings rows for %s", provider, ticker)
	}

	return events, nil
}

func parseFlexibleEarningsPayload(provider string, ticker string, payload any) []earnings.Event {
	rows := []map[string]any{}
	collectFlexibleEarningsRows(payload, &rows)

	events := make([]earnings.Event, 0, len(rows))
	for _, row := range rows {
		eventDate := flexibleFieldString(row,
			"date",
			"reportdate",
			"reportDate",
			"report_date",
			"reportedDate",
			"reported_date",
			"pricedate",
			"priceDate",
		)
		if eventDate == "" {
			continue
		}

		rowTicker := strings.ToUpper(flexibleFieldString(row, "ticker", "symbol"))
		if rowTicker == "" {
			rowTicker = ticker
		}

		quarter := flexibleFieldString(row,
			"fiscalQuarter",
			"fiscal_quarter",
			"quarter",
			"period",
			"fiscalDateEnding",
			"fiscal_date_ending",
		)

		estimate, estimateValid := cleanFallbackEPSValue(flexibleFieldString(row,
			"epsEstimate",
			"eps_estimate",
			"estimatedEPS",
			"estimated_eps",
			"estimate",
		))

		actual, actualValid := cleanFallbackEPSActualValue(flexibleFieldString(row,
			"epsActual",
			"eps_actual",
			"actualEPS",
			"actual_eps",
			"reportedEPS",
			"reported_eps",
			"eps",
			"actual",
		))

		events = append(events, earnings.Event{
			Ticker:        rowTicker,
			EventDate:     eventDate,
			Quarter:       quarter,
			EPSEstimate:   estimate,
			EPSActual:     actual,
			ReactionPct:   "pending",
			Reaction1DPct: "n/a",
			Reaction3DPct: "n/a",
			Reaction1WPct: "n/a",
			Notes:         epsStateNotes("Source: "+provider+" earnings API", estimateValid, actualValid),
		})
	}

	if len(events) > 16 {
		return events[:16]
	}
	return events
}

func collectFlexibleEarningsRows(value any, rows *[]map[string]any) {
	switch typed := value.(type) {
	case []any:
		for _, item := range typed {
			collectFlexibleEarningsRows(item, rows)
		}
	case map[string]any:
		if looksLikeFlexibleEarningsRow(typed) {
			*rows = append(*rows, typed)
		}
		for _, child := range typed {
			collectFlexibleEarningsRows(child, rows)
		}
	}
}

func looksLikeFlexibleEarningsRow(row map[string]any) bool {
	eventDate := flexibleFieldString(row,
		"date",
		"reportdate",
		"reportDate",
		"report_date",
		"reportedDate",
		"reported_date",
		"pricedate",
		"priceDate",
	)
	if eventDate == "" {
		return false
	}

	estimate := flexibleFieldString(row,
		"epsEstimate",
		"eps_estimate",
		"estimatedEPS",
		"estimated_eps",
		"estimate",
	)
	actual := flexibleFieldString(row,
		"epsActual",
		"eps_actual",
		"actualEPS",
		"actual_eps",
		"reportedEPS",
		"reported_eps",
		"eps",
		"actual",
	)

	return estimate != "" || actual != ""
}

func flexibleFieldString(row map[string]any, keys ...string) string {
	for _, wanted := range keys {
		for actualKey, value := range row {
			if strings.EqualFold(strings.TrimSpace(actualKey), wanted) {
				return flexibleValueString(value)
			}
		}
	}
	return ""
}

func flexibleValueString(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return cleanFlexibleText(typed)
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case float32:
		return strconv.FormatFloat(float64(typed), 'f', -1, 64)
	case int:
		return strconv.Itoa(typed)
	case int64:
		return strconv.FormatInt(typed, 10)
	case json.Number:
		return typed.String()
	default:
		return cleanFlexibleText(fmt.Sprint(typed))
	}
}

func cleanFlexibleText(value string) string {
	value = strings.TrimSpace(value)
	if value == "" ||
		strings.EqualFold(value, "none") ||
		strings.EqualFold(value, "null") ||
		strings.EqualFold(value, "n/a") ||
		value == "-" ||
		value == "--" {
		return ""
	}
	return value
}

func cleanFallbackEPSValue(value string) (string, bool) {
	value = normalizeEPSNumberText(value)
	if value == "" {
		return "n/a", false
	}
	return value, true
}

func cleanFallbackEPSActualValue(value string) (string, bool) {
	value = normalizeEPSNumberText(value)
	if value == "" {
		return "n/a", false
	}
	return value, true
}

func normalizeEPSNumberText(value string) string {
	value = strings.TrimSpace(value)
	value = strings.ReplaceAll(value, ",", "")
	value = strings.ReplaceAll(value, "$", "")

	if value == "" {
		return ""
	}

	parsed, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return value
	}

	return fmt.Sprintf("%.2f", parsed)
}

func isFallbackZeroEPS(value string) bool {
	parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	if err != nil {
		return false
	}
	return parsed == 0
}

package marketdata

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type PriceTargetConsensus struct {
	Ticker         string
	ProviderSymbol string
	High           float64
	Low            float64
	Consensus      float64
	Median         float64
	CurrentPrice   float64
	UpsidePercent  float64
}

type FMPPriceTargetClient struct {
	apiKey     string
	httpClient *http.Client
}

func NewFMPPriceTargetClient(apiKey string) *FMPPriceTargetClient {
	return &FMPPriceTargetClient{
		apiKey:     strings.TrimSpace(apiKey),
		httpClient: &http.Client{Timeout: 20 * time.Second},
	}
}

func (c *FMPPriceTargetClient) FetchConsensus(ctx context.Context, ticker string) (PriceTargetConsensus, error) {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))
	if ticker == "" {
		return PriceTargetConsensus{}, fmt.Errorf("ticker is required")
	}

	if c.apiKey == "" {
		return PriceTargetConsensus{}, fmt.Errorf("FMP API key is required")
	}

	endpoint := fmt.Sprintf(
		"https://financialmodelingprep.com/stable/price-target-consensus?symbol=%s&apikey=%s",
		url.QueryEscape(ticker),
		url.QueryEscape(c.apiKey),
	)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return PriceTargetConsensus{}, err
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return PriceTargetConsensus{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return PriceTargetConsensus{}, fmt.Errorf("FMP price target request failed: status %d", resp.StatusCode)
	}

	var payload []fmpPriceTargetConsensusResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return PriceTargetConsensus{}, err
	}

	if len(payload) == 0 {
		return PriceTargetConsensus{}, fmt.Errorf("no price target consensus found for %s", ticker)
	}

	item := payload[0]

	return PriceTargetConsensus{
		Ticker:         ticker,
		ProviderSymbol: ticker,
		High:           item.TargetHigh,
		Low:            item.TargetLow,
		Consensus:      item.TargetConsensus,
		Median:         item.TargetMedian,
		CurrentPrice:   item.CurrentPrice,
		UpsidePercent:  item.UpsidePercent,
	}, nil
}

type fmpPriceTargetConsensusResponse struct {
	Symbol          string  `json:"symbol"`
	TargetHigh      float64 `json:"targetHigh"`
	TargetLow       float64 `json:"targetLow"`
	TargetConsensus float64 `json:"targetConsensus"`
	TargetMedian    float64 `json:"targetMedian"`
	CurrentPrice    float64 `json:"currentPrice"`
	UpsidePercent   float64 `json:"upsidePercent"`
}
type SentiSensePriceTargetClient struct {
	apiKey     string
	httpClient *http.Client
}

func NewSentiSensePriceTargetClient(apiKey string) *SentiSensePriceTargetClient {
	return &SentiSensePriceTargetClient{
		apiKey:     strings.TrimSpace(apiKey),
		httpClient: &http.Client{Timeout: 20 * time.Second},
	}
}

func (c *SentiSensePriceTargetClient) FetchConsensus(ctx context.Context, ticker string) (PriceTargetConsensus, error) {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))
	if ticker == "" {
		return PriceTargetConsensus{}, fmt.Errorf("ticker is required")
	}

	if c.apiKey == "" {
		return PriceTargetConsensus{}, fmt.Errorf("SentiSense API key is required")
	}

	endpoint := fmt.Sprintf(
		"https://app.sentisense.ai/api/v1/analyst/%s/consensus",
		url.PathEscape(ticker),
	)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return PriceTargetConsensus{}, err
	}

	req.Header.Set("X-SentiSense-API-Key", c.apiKey)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return PriceTargetConsensus{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return PriceTargetConsensus{}, fmt.Errorf("SentiSense analyst consensus request failed: status %d", resp.StatusCode)
	}

	var payload any
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return PriceTargetConsensus{}, err
	}

	target := firstPositiveJSONNumber(payload,
		"targetMean",
		"targetConsensus",
		"consensus",
		"mean",
		"analystTargetPrice",
		"priceTarget",
	)

	if target <= 0 {
		return PriceTargetConsensus{}, fmt.Errorf("no SentiSense analyst target found for %s", ticker)
	}

	return PriceTargetConsensus{
		Ticker:         ticker,
		ProviderSymbol: ticker,
		High:           firstPositiveJSONNumber(payload, "targetHigh", "high"),
		Low:            firstPositiveJSONNumber(payload, "targetLow", "low"),
		Consensus:      target,
		Median:         firstPositiveJSONNumber(payload, "targetMedian", "median", "targetMean", "targetConsensus", "consensus", "mean"),
		CurrentPrice:   firstPositiveJSONNumber(payload, "currentPrice", "previousClose"),
		UpsidePercent:  firstJSONNumber(payload, "upsidePercent", "upsideToCurrent"),
	}, nil
}

func firstPositiveFloat(values ...float64) float64 {
	for _, value := range values {
		if value > 0 {
			return value
		}
	}

	return 0
}

func firstPositiveJSONNumber(payload any, keys ...string) float64 {
	value, ok := findJSONNumber(payload, true, keys...)
	if !ok {
		return 0
	}

	return value
}

func firstJSONNumber(payload any, keys ...string) float64 {
	value, ok := findJSONNumber(payload, false, keys...)
	if !ok {
		return 0
	}

	return value
}

func findJSONNumber(payload any, positiveOnly bool, keys ...string) (float64, bool) {
	wanted := map[string]bool{}
	for _, key := range keys {
		wanted[normalizeJSONKey(key)] = true
	}

	values := collectJSONNumbers(payload, wanted)
	for _, value := range values {
		if positiveOnly && value <= 0 {
			continue
		}
		if !positiveOnly && value == 0 {
			continue
		}

		return value, true
	}

	return 0, false
}

func collectJSONNumbers(payload any, wanted map[string]bool) []float64 {
	values := []float64{}

	switch typed := payload.(type) {
	case map[string]any:
		for key, value := range typed {
			normalized := normalizeJSONKey(key)
			if wanted[normalized] {
				if parsed, ok := jsonNumberValue(value); ok {
					values = append(values, parsed)
				}
			}
		}
		for _, value := range typed {
			values = append(values, collectJSONNumbers(value, wanted)...)
		}
	case []any:
		for _, value := range typed {
			values = append(values, collectJSONNumbers(value, wanted)...)
		}
	}

	return values
}

func jsonNumberValue(value any) (float64, bool) {
	switch typed := value.(type) {
	case float64:
		return typed, true
	case string:
		parsed, err := parseFlexibleFloat(typed)
		return parsed, err == nil
	case json.Number:
		parsed, err := typed.Float64()
		return parsed, err == nil
	default:
		return 0, false
	}
}

func normalizeJSONKey(key string) string {
	key = strings.ToLower(strings.TrimSpace(key))
	key = strings.ReplaceAll(key, "_", "")
	key = strings.ReplaceAll(key, "-", "")
	key = strings.ReplaceAll(key, " ", "")

	return key
}

type FinnhubPriceTargetClient struct {
	apiKey     string
	httpClient *http.Client
}

func NewFinnhubPriceTargetClient(apiKey string) *FinnhubPriceTargetClient {
	return &FinnhubPriceTargetClient{
		apiKey:     strings.TrimSpace(apiKey),
		httpClient: &http.Client{Timeout: 20 * time.Second},
	}
}

func (c *FinnhubPriceTargetClient) FetchConsensus(ctx context.Context, ticker string) (PriceTargetConsensus, error) {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))
	if ticker == "" {
		return PriceTargetConsensus{}, fmt.Errorf("ticker is required")
	}

	if c.apiKey == "" {
		return PriceTargetConsensus{}, fmt.Errorf("Finnhub API key is required")
	}

	endpoint := fmt.Sprintf(
		"https://finnhub.io/api/v1/stock/price-target?symbol=%s&token=%s",
		url.QueryEscape(ticker),
		url.QueryEscape(c.apiKey),
	)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return PriceTargetConsensus{}, err
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return PriceTargetConsensus{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return PriceTargetConsensus{}, fmt.Errorf("Finnhub price target request failed: status %d", resp.StatusCode)
	}

	var payload finnhubPriceTargetResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return PriceTargetConsensus{}, err
	}

	if payload.TargetMean <= 0 {
		return PriceTargetConsensus{}, fmt.Errorf("no Finnhub price target found for %s", ticker)
	}

	return PriceTargetConsensus{
		Ticker:         ticker,
		ProviderSymbol: ticker,
		High:           payload.TargetHigh,
		Low:            payload.TargetLow,
		Consensus:      payload.TargetMean,
		Median:         payload.TargetMedian,
	}, nil
}

type finnhubPriceTargetResponse struct {
	Symbol       string  `json:"symbol"`
	TargetHigh   float64 `json:"targetHigh"`
	TargetLow    float64 `json:"targetLow"`
	TargetMean   float64 `json:"targetMean"`
	TargetMedian float64 `json:"targetMedian"`
	LastUpdated  string  `json:"lastUpdated"`
}

type AlphaVantagePriceTargetClient struct {
	apiKey     string
	httpClient *http.Client
}

func NewAlphaVantagePriceTargetClient(apiKey string) *AlphaVantagePriceTargetClient {
	return &AlphaVantagePriceTargetClient{
		apiKey:     strings.TrimSpace(apiKey),
		httpClient: &http.Client{Timeout: 20 * time.Second},
	}
}

func (c *AlphaVantagePriceTargetClient) FetchConsensus(ctx context.Context, ticker string) (PriceTargetConsensus, error) {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))
	if ticker == "" {
		return PriceTargetConsensus{}, fmt.Errorf("ticker is required")
	}

	if c.apiKey == "" {
		return PriceTargetConsensus{}, fmt.Errorf("Alpha Vantage API key is required")
	}

	endpoint := fmt.Sprintf(
		"https://www.alphavantage.co/query?function=OVERVIEW&symbol=%s&apikey=%s",
		url.QueryEscape(ticker),
		url.QueryEscape(c.apiKey),
	)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return PriceTargetConsensus{}, err
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return PriceTargetConsensus{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return PriceTargetConsensus{}, fmt.Errorf("Alpha Vantage overview request failed: status %d", resp.StatusCode)
	}

	var payload alphaVantageOverviewResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return PriceTargetConsensus{}, err
	}

	target, err := parseFlexibleFloat(payload.AnalystTargetPrice)
	if err != nil || target <= 0 {
		return PriceTargetConsensus{}, fmt.Errorf("no Alpha Vantage analyst target found for %s", ticker)
	}

	return PriceTargetConsensus{
		Ticker:         ticker,
		ProviderSymbol: ticker,
		Consensus:      target,
		Median:         target,
	}, nil
}

type alphaVantageOverviewResponse struct {
	Symbol             string `json:"Symbol"`
	AnalystTargetPrice string `json:"AnalystTargetPrice"`
}

func parseFlexibleFloat(value string) (float64, error) {
	value = strings.TrimSpace(value)
	value = strings.ReplaceAll(value, ",", "")
	value = strings.ReplaceAll(value, "$", "")

	if value == "" || strings.EqualFold(value, "none") || strings.EqualFold(value, "n/a") || value == "-" {
		return 0, fmt.Errorf("empty numeric value")
	}

	parsed, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return 0, err
	}

	return parsed, nil
}

func (c *AlphaVantagePriceTargetClient) FetchCurrentPrice(ctx context.Context, ticker string) (float64, error) {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))
	if ticker == "" {
		return 0, fmt.Errorf("ticker is required")
	}

	if c.apiKey == "" {
		return 0, fmt.Errorf("Alpha Vantage API key is required")
	}

	endpoint := fmt.Sprintf(
		"https://www.alphavantage.co/query?function=GLOBAL_QUOTE&symbol=%s&apikey=%s",
		url.QueryEscape(ticker),
		url.QueryEscape(c.apiKey),
	)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return 0, err
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return 0, fmt.Errorf("Alpha Vantage quote request failed: status %d", resp.StatusCode)
	}

	var payload alphaVantageGlobalQuoteResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return 0, err
	}

	previousClose, previousCloseErr := parseFlexibleFloat(payload.GlobalQuote.PreviousClose)
	if previousCloseErr == nil && previousClose > 0 {
		return previousClose, nil
	}

	price, err := parseFlexibleFloat(payload.GlobalQuote.Price)
	if err != nil || price <= 0 {
		return 0, fmt.Errorf("no Alpha Vantage quote found for %s", ticker)
	}

	return price, nil
}

type alphaVantageGlobalQuoteResponse struct {
	GlobalQuote struct {
		Price         string `json:"05. price"`
		PreviousClose string `json:"08. previous close"`
	} `json:"Global Quote"`
}

func FetchStooqCurrentPrice(ctx context.Context, ticker string) (float64, error) {
	ticker = strings.ToLower(strings.TrimSpace(ticker))
	if ticker == "" {
		return 0, fmt.Errorf("ticker is required")
	}

	endpoint := fmt.Sprintf(
		"https://stooq.com/q/d/l/?s=%s.us&i=d",
		url.QueryEscape(ticker),
	)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Accept", "text/csv")
	req.Header.Set("User-Agent", "EarningsIntel/1.0")

	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return 0, fmt.Errorf("Stooq quote request failed: status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, err
	}

	contentType := strings.ToLower(resp.Header.Get("Content-Type"))
	trimmedBody := strings.TrimSpace(string(body))
	if strings.Contains(contentType, "html") || strings.HasPrefix(trimmedBody, "<") || strings.Contains(strings.ToLower(trimmedBody), "<html") {
		return 0, fmt.Errorf("Stooq returned non-CSV response for %s", ticker)
	}

	records, err := csv.NewReader(strings.NewReader(trimmedBody)).ReadAll()
	if err != nil {
		return 0, err
	}

	if len(records) < 2 {
		return 0, fmt.Errorf("no Stooq quote found for %s", ticker)
	}

	latest := records[len(records)-1]
	if len(latest) < 5 {
		return 0, fmt.Errorf("invalid Stooq quote row for %s", ticker)
	}

	closeValue := strings.TrimSpace(latest[4])
	if closeValue == "" || strings.EqualFold(closeValue, "N/D") {
		return 0, fmt.Errorf("Stooq returned no close for %s", ticker)
	}

	price, err := parseFlexibleFloat(closeValue)
	if err != nil || price <= 0 {
		return 0, fmt.Errorf("invalid Stooq quote for %s", ticker)
	}

	return price, nil
}

func FetchNasdaqCurrentPrice(ctx context.Context, ticker string) (float64, error) {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))
	if ticker == "" {
		return 0, fmt.Errorf("ticker is required")
	}

	endpoint := fmt.Sprintf(
		"https://api.nasdaq.com/api/quote/%s/info?assetclass=stocks",
		url.PathEscape(ticker),
	)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("Referer", "https://www.nasdaq.com/")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0 Safari/537.36")

	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return 0, fmt.Errorf("Nasdaq quote request failed: status %d", resp.StatusCode)
	}

	var payload nasdaqQuoteResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return 0, err
	}

	price, err := parseFlexibleFloat(payload.Data.PrimaryData.LastSalePrice)
	if err != nil || price <= 0 {
		return 0, fmt.Errorf("no Nasdaq quote found for %s", ticker)
	}

	return price, nil
}

type nasdaqQuoteResponse struct {
	Data struct {
		PrimaryData struct {
			LastSalePrice string `json:"lastSalePrice"`
		} `json:"primaryData"`
	} `json:"data"`
}

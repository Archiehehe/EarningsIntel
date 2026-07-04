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

type TickerProfile struct {
	Symbol          string
	CompanyName     string
	WebsiteURL      string
	Exchange        string
	Country         string
	Currency        string
	SecurityType    string
	IsForeignIssuer bool
	IsADR           bool
	ProviderName    string
}

type TickerAlias struct {
	ProviderName string
	Symbol       string
	CompanyName  string
	AliasType    string
}

func (c *AlphaVantagePriceTargetClient) FetchProfile(ctx context.Context, ticker string) (TickerProfile, []TickerAlias, error) {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))
	if ticker == "" {
		return TickerProfile{}, nil, fmt.Errorf("ticker is required")
	}
	if c.apiKey == "" {
		return TickerProfile{}, nil, fmt.Errorf("Alpha Vantage API key is required")
	}

	endpoint := fmt.Sprintf(
		"https://www.alphavantage.co/query?function=OVERVIEW&symbol=%s&apikey=%s",
		url.QueryEscape(ticker),
		url.QueryEscape(c.apiKey),
	)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return TickerProfile{}, nil, err
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return TickerProfile{}, nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return TickerProfile{}, nil, fmt.Errorf("Alpha Vantage profile request failed: status %d", resp.StatusCode)
	}

	var payload alphaVantageProfileResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return TickerProfile{}, nil, err
	}

	symbol := strings.ToUpper(strings.TrimSpace(payload.Symbol))
	if symbol == "" {
		return TickerProfile{}, nil, fmt.Errorf("no Alpha Vantage profile found for %s", ticker)
	}

	profile := TickerProfile{
		Symbol:          symbol,
		CompanyName:     strings.TrimSpace(payload.Name),
		WebsiteURL:      strings.TrimSpace(payload.OfficialSite),
		Exchange:        strings.TrimSpace(payload.Exchange),
		Country:         strings.TrimSpace(payload.Country),
		Currency:        strings.TrimSpace(payload.Currency),
		SecurityType:    strings.TrimSpace(payload.AssetType),
		IsForeignIssuer: isForeignCountry(payload.Country),
		IsADR:           containsADR(payload.Name, payload.AssetType, payload.Description),
		ProviderName:    "alpha",
	}

	aliases := []TickerAlias{{ProviderName: "alpha", Symbol: symbol, CompanyName: profile.CompanyName, AliasType: "profile"}}

	return profile, aliases, nil
}

type alphaVantageProfileResponse struct {
	Symbol       string `json:"Symbol"`
	Name         string `json:"Name"`
	Exchange     string `json:"Exchange"`
	Currency     string `json:"Currency"`
	Country      string `json:"Country"`
	AssetType    string `json:"AssetType"`
	Description  string `json:"Description"`
	OfficialSite string `json:"OfficialSite"`
}

func (c *FMPPriceTargetClient) FetchProfile(ctx context.Context, ticker string) (TickerProfile, []TickerAlias, error) {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))
	if ticker == "" {
		return TickerProfile{}, nil, fmt.Errorf("ticker is required")
	}
	if c.apiKey == "" {
		return TickerProfile{}, nil, fmt.Errorf("FMP API key is required")
	}

	endpoint := fmt.Sprintf(
		"https://financialmodelingprep.com/stable/profile?symbol=%s&apikey=%s",
		url.QueryEscape(ticker),
		url.QueryEscape(c.apiKey),
	)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return TickerProfile{}, nil, err
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return TickerProfile{}, nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return TickerProfile{}, nil, fmt.Errorf("FMP profile request failed: status %d", resp.StatusCode)
	}

	var rows []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&rows); err != nil {
		return TickerProfile{}, nil, err
	}
	if len(rows) == 0 {
		return TickerProfile{}, nil, fmt.Errorf("no FMP profile found for %s", ticker)
	}

	row := rows[0]
	symbol := strings.ToUpper(firstMapString(row, "symbol", "ticker"))
	if symbol == "" {
		return TickerProfile{}, nil, fmt.Errorf("no FMP profile symbol found for %s", ticker)
	}

	companyName := firstMapString(row, "companyName", "company_name", "name")
	securityType := firstMapString(row, "type", "securityType", "assetType")
	country := firstMapString(row, "country")
	profile := TickerProfile{
		Symbol:          symbol,
		CompanyName:     companyName,
		WebsiteURL:      firstMapString(row, "website", "webSite", "url"),
		Exchange:        firstMapString(row, "exchangeShortName", "exchange", "exchangeName"),
		Country:         country,
		Currency:        firstMapString(row, "currency"),
		SecurityType:    securityType,
		IsForeignIssuer: isForeignCountry(country),
		IsADR:           containsADR(companyName, securityType, firstMapString(row, "description")),
		ProviderName:    "fmp",
	}

	aliases := []TickerAlias{{ProviderName: "fmp", Symbol: symbol, CompanyName: profile.CompanyName, AliasType: "profile"}}

	return profile, aliases, nil
}

func (c *FMPPriceTargetClient) SearchSymbols(ctx context.Context, ticker string) ([]TickerAlias, error) {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))
	if ticker == "" {
		return nil, fmt.Errorf("ticker is required")
	}
	if c.apiKey == "" {
		return nil, fmt.Errorf("FMP API key is required")
	}

	endpoint := fmt.Sprintf(
		"https://financialmodelingprep.com/stable/search-symbol?query=%s&limit=10&apikey=%s",
		url.QueryEscape(ticker),
		url.QueryEscape(c.apiKey),
	)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("FMP search request failed: status %d", resp.StatusCode)
	}

	var rows []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&rows); err != nil {
		return nil, err
	}

	aliases := []TickerAlias{}
	for _, row := range rows {
		symbol := firstMapString(row, "symbol", "ticker")
		if strings.TrimSpace(symbol) == "" {
			continue
		}
		aliases = append(aliases, TickerAlias{
			ProviderName: "fmp",
			Symbol:       strings.ToUpper(strings.TrimSpace(symbol)),
			CompanyName:  firstMapString(row, "name", "companyName", "company_name"),
			AliasType:    "search",
		})
	}

	return aliases, nil
}

func (c *FinnhubPriceTargetClient) FetchProfile(ctx context.Context, ticker string) (TickerProfile, []TickerAlias, error) {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))
	if ticker == "" {
		return TickerProfile{}, nil, fmt.Errorf("ticker is required")
	}
	if c.apiKey == "" {
		return TickerProfile{}, nil, fmt.Errorf("Finnhub API key is required")
	}

	endpoint := fmt.Sprintf(
		"https://finnhub.io/api/v1/stock/profile2?symbol=%s&token=%s",
		url.QueryEscape(ticker),
		url.QueryEscape(c.apiKey),
	)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return TickerProfile{}, nil, err
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return TickerProfile{}, nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return TickerProfile{}, nil, fmt.Errorf("Finnhub profile request failed: status %d", resp.StatusCode)
	}

	var payload finnhubProfileResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return TickerProfile{}, nil, err
	}

	symbol := strings.ToUpper(strings.TrimSpace(firstNonEmpty(payload.Ticker, ticker)))
	if strings.TrimSpace(payload.Name) == "" && strings.TrimSpace(payload.Country) == "" {
		return TickerProfile{}, nil, fmt.Errorf("no Finnhub profile found for %s", ticker)
	}

	profile := TickerProfile{
		Symbol:          symbol,
		CompanyName:     strings.TrimSpace(payload.Name),
		WebsiteURL:      strings.TrimSpace(payload.WebURL),
		Exchange:        strings.TrimSpace(payload.Exchange),
		Country:         strings.TrimSpace(payload.Country),
		Currency:        strings.TrimSpace(payload.Currency),
		SecurityType:    strings.TrimSpace(payload.ShareClassFIGI),
		IsForeignIssuer: isForeignCountry(payload.Country),
		IsADR:           containsADR(payload.Name, payload.ShareClassFIGI),
		ProviderName:    "finnhub",
	}

	aliases := []TickerAlias{{ProviderName: "finnhub", Symbol: symbol, CompanyName: profile.CompanyName, AliasType: "profile"}}

	return profile, aliases, nil
}

type finnhubProfileResponse struct {
	Country        string `json:"country"`
	Currency       string `json:"currency"`
	Exchange       string `json:"exchange"`
	Name           string `json:"name"`
	Ticker         string `json:"ticker"`
	ShareClassFIGI string `json:"shareClassFIGI"`
	WebURL         string `json:"weburl"`
}

func (c *FinnhubPriceTargetClient) SearchSymbols(ctx context.Context, ticker string) ([]TickerAlias, error) {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))
	if ticker == "" {
		return nil, fmt.Errorf("ticker is required")
	}
	if c.apiKey == "" {
		return nil, fmt.Errorf("Finnhub API key is required")
	}

	endpoint := fmt.Sprintf(
		"https://finnhub.io/api/v1/search?q=%s&token=%s",
		url.QueryEscape(ticker),
		url.QueryEscape(c.apiKey),
	)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("Finnhub search request failed: status %d", resp.StatusCode)
	}

	var payload finnhubSearchResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}

	aliases := []TickerAlias{}
	for _, item := range payload.Result {
		symbol := strings.TrimSpace(item.Symbol)
		if symbol == "" {
			continue
		}
		aliases = append(aliases, TickerAlias{ProviderName: "finnhub", Symbol: strings.ToUpper(symbol), CompanyName: strings.TrimSpace(item.Description), AliasType: "search"})
	}

	return aliases, nil
}

type finnhubSearchResponse struct {
	Result []struct {
		Symbol      string `json:"symbol"`
		Description string `json:"description"`
		Type        string `json:"type"`
	} `json:"result"`
}

func FetchNasdaqProfile(ctx context.Context, ticker string) (TickerProfile, []TickerAlias, error) {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))
	if ticker == "" {
		return TickerProfile{}, nil, fmt.Errorf("ticker is required")
	}

	endpoint := fmt.Sprintf(
		"https://api.nasdaq.com/api/quote/%s/info?assetclass=stocks",
		url.PathEscape(ticker),
	)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return TickerProfile{}, nil, err
	}
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("Referer", "https://www.nasdaq.com/")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0 Safari/537.36")

	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return TickerProfile{}, nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return TickerProfile{}, nil, fmt.Errorf("Nasdaq profile request failed: status %d", resp.StatusCode)
	}

	var payload nasdaqProfileResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return TickerProfile{}, nil, err
	}

	symbol := strings.ToUpper(strings.TrimSpace(firstNonEmpty(payload.Data.Symbol, ticker)))
	companyName := strings.TrimSpace(payload.Data.CompanyName)
	if companyName == "" {
		companyName = strings.TrimSpace(payload.Data.Company)
	}

	if symbol == "" || companyName == "" {
		return TickerProfile{}, nil, fmt.Errorf("no Nasdaq profile found for %s", ticker)
	}

	securityType := firstNonEmpty(payload.Data.AssetClass, payload.Data.StockType)
	profile := TickerProfile{
		Symbol:          symbol,
		CompanyName:     companyName,
		Exchange:        strings.TrimSpace(payload.Data.Exchange),
		Country:         strings.TrimSpace(payload.Data.Country),
		Currency:        strings.TrimSpace(payload.Data.Currency),
		SecurityType:    strings.TrimSpace(securityType),
		IsForeignIssuer: isForeignCountry(payload.Data.Country),
		IsADR:           containsADR(companyName, securityType),
		ProviderName:    "nasdaq",
	}

	aliases := []TickerAlias{{ProviderName: "nasdaq", Symbol: symbol, CompanyName: profile.CompanyName, AliasType: "profile"}}

	return profile, aliases, nil
}

type nasdaqProfileResponse struct {
	Data struct {
		Symbol      string `json:"symbol"`
		CompanyName string `json:"companyName"`
		Company     string `json:"company"`
		Exchange    string `json:"exchange"`
		Country     string `json:"country"`
		Currency    string `json:"currency"`
		AssetClass  string `json:"assetClass"`
		StockType   string `json:"stockType"`
	} `json:"data"`
}

func FetchSECProfile(ctx context.Context, ticker string) (TickerProfile, []TickerAlias, error) {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))
	if ticker == "" {
		return TickerProfile{}, nil, fmt.Errorf("ticker is required")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://www.sec.gov/files/company_tickers.json", nil)
	if err != nil {
		return TickerProfile{}, nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "EarningsIntel/1.0 contact@example.com")

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return TickerProfile{}, nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return TickerProfile{}, nil, fmt.Errorf("SEC ticker request failed: status %d", resp.StatusCode)
	}

	var data map[string]struct {
		CIK    int    `json:"cik_str"`
		Ticker string `json:"ticker"`
		Title  string `json:"title"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return TickerProfile{}, nil, err
	}

	for _, company := range data {
		if !strings.EqualFold(company.Ticker, ticker) {
			continue
		}

		symbol := strings.ToUpper(strings.TrimSpace(company.Ticker))
		securityType := ""
		if containsADR(company.Title) {
			securityType = "ADR"
		}
		profile := TickerProfile{
			Symbol:          symbol,
			CompanyName:     strings.TrimSpace(company.Title),
			SecurityType:    securityType,
			IsADR:           securityType == "ADR",
			IsForeignIssuer: securityType == "ADR",
			ProviderName:    "sec",
		}
		aliases := []TickerAlias{
			{ProviderName: "sec", Symbol: symbol, CompanyName: profile.CompanyName, AliasType: "sec_ticker"},
			{ProviderName: "sec", Symbol: fmt.Sprintf("%010d", company.CIK), CompanyName: profile.CompanyName, AliasType: "cik"},
		}

		return profile, aliases, nil
	}

	return TickerProfile{}, nil, fmt.Errorf("no SEC ticker profile found for %s", ticker)
}

func isForeignCountry(country string) bool {
	normalized := strings.ToLower(strings.TrimSpace(country))
	if normalized == "" {
		return false
	}

	switch normalized {
	case "us", "usa", "united states", "united states of america":
		return false
	default:
		return true
	}
}

func containsADR(values ...string) bool {
	for _, value := range values {
		normalized := strings.ToLower(strings.TrimSpace(value))
		if normalized == "" {
			continue
		}
		if strings.Contains(normalized, " adr") ||
			strings.Contains(normalized, "ads") ||
			strings.Contains(normalized, "american depositary") ||
			strings.Contains(normalized, "depositary receipt") {
			return true
		}
	}

	return false
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			return value
		}
	}

	return ""
}

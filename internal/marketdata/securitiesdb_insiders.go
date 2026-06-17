package marketdata

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"insider-earnings-tracker/internal/insiders"
)

type SecuritiesDBInsiderClient struct {
	httpClient *http.Client
}

func NewSecuritiesDBInsiderClient() *SecuritiesDBInsiderClient {
	return &SecuritiesDBInsiderClient{
		httpClient: &http.Client{Timeout: 20 * time.Second},
	}
}

func (c *SecuritiesDBInsiderClient) FetchTransactions(ctx context.Context, ticker string) ([]insiders.Transaction, error) {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))
	if ticker == "" {
		return nil, fmt.Errorf("ticker is required")
	}

	url := fmt.Sprintf("https://securitiesdb.com/api/v1/stocks/%s/insider-activity", ticker)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("securitiesdb insider request failed: status %d", resp.StatusCode)
	}

	var payload securitiesDBInsiderResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}

	recent := payload.Data.InsiderTransactions.Recent
	transactions := make([]insiders.Transaction, 0, len(recent))

	for _, item := range recent {
		transactionType := strings.TrimSpace(item.Type)
		label := normalizeInsiderLabel(transactionType)

		price := 0.0
		if item.Shares > 0 && item.Value > 0 {
			price = item.Value / float64(item.Shares)
		}

		transactions = append(transactions, insiders.Transaction{
			Ticker:           ticker,
			FilingDate:       strings.TrimSpace(item.Date),
			TransactionDate:  strings.TrimSpace(item.Date),
			Name:             strings.TrimSpace(item.Insider),
			TransactionCode:  transactionType,
			TransactionLabel: label,
			Shares:           item.Shares,
			Price:            price,
			Value:            item.Value,
		})
	}

	return transactions, nil
}

type securitiesDBInsiderResponse struct {
	Data struct {
		InsiderTransactions struct {
			Recent []securitiesDBInsiderTransaction `json:"recent"`
		} `json:"insider_transactions"`
	} `json:"data"`
}

type securitiesDBInsiderTransaction struct {
	Date    string  `json:"date"`
	Insider string  `json:"insider"`
	Type    string  `json:"type"`
	Value   float64 `json:"value"`
	Shares  int64   `json:"shares"`
}

func normalizeInsiderLabel(transactionType string) string {
	switch strings.ToLower(strings.TrimSpace(transactionType)) {
	case "buy", "purchase", "acquisition":
		return "Purchase"
	case "sell", "sale", "disposition":
		return "Sale"
	case "award", "grant":
		return "Award"
	case "option exercise", "exercise":
		return "Option exercise"
	default:
		if strings.TrimSpace(transactionType) == "" {
			return "Other"
		}
		return strings.TrimSpace(transactionType)
	}
}

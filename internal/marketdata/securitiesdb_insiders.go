package marketdata

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"

	"insider-earnings-tracker/internal/insiders"
)

type SecuritiesDBInsiderClient struct {
	client *http.Client
}

type securitiesDBInsiderResponse struct {
	InsiderTransactions securitiesDBInsiderTransactions `json:"insider_transactions"`
}

type securitiesDBInsiderTransactions struct {
	NetBuySellRatio float64                    `json:"net_buy_sell_ratio"`
	Recent          []securitiesDBInsiderTrade `json:"recent"`
}

type securitiesDBInsiderTrade struct {
	Date   string  `json:"date"`
	Name   string  `json:"name"`
	Type   string  `json:"type"`
	Shares int64   `json:"shares"`
	Value  float64 `json:"value"`
	Price  float64 `json:"price"`
	Filing string  `json:"filing_date"`
	Code   string  `json:"transaction_code"`
}

func NewSecuritiesDBInsiderClient() *SecuritiesDBInsiderClient {
	return &SecuritiesDBInsiderClient{
		client: &http.Client{
			Timeout: 15 * time.Second,
		},
	}
}

func (c *SecuritiesDBInsiderClient) FetchTransactions(ctx context.Context, ticker string) ([]insiders.Transaction, error) {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))
	if ticker == "" {
		return nil, fmt.Errorf("ticker is required")
	}

	endpoint := "https://securitiesdb.com/api/v1/stocks/" + ticker + "/insider-activity"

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
		return nil, fmt.Errorf("SecuritiesDB insider activity request failed with status %d", resp.StatusCode)
	}

	var data securitiesDBInsiderResponse
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return nil, err
	}

	transactions := make([]insiders.Transaction, 0, len(data.InsiderTransactions.Recent))

	for _, row := range data.InsiderTransactions.Recent {
		name := strings.TrimSpace(row.Name)
		transactionDate := strings.TrimSpace(row.Date)

		if name == "" || transactionDate == "" {
			continue
		}

		transactions = append(transactions, insiders.Transaction{
			Ticker:           ticker,
			FilingDate:       strings.TrimSpace(row.Filing),
			TransactionDate:  transactionDate,
			Name:             name,
			TransactionCode:  strings.ToUpper(strings.TrimSpace(row.Code)),
			TransactionLabel: normalizeInsiderLabel(row.Type, row.Shares),
			Shares:           row.Shares,
			Price:            row.Price,
			Value:            math.Abs(row.Value),
		})
	}

	if len(transactions) > 20 {
		transactions = transactions[:20]
	}

	return transactions, nil
}

func normalizeInsiderLabel(raw string, shares int64) string {
	value := strings.ToLower(strings.TrimSpace(raw))

	switch {
	case strings.Contains(value, "buy"), strings.Contains(value, "purchase"):
		return "Buy"
	case strings.Contains(value, "sell"), strings.Contains(value, "sale"):
		return "Sale"
	case strings.Contains(value, "award"):
		return "Award"
	case strings.Contains(value, "option"):
		return "Option exercise"
	}

	if shares > 0 {
		return "Buy"
	}

	if shares < 0 {
		return "Sale"
	}

	return "Transaction"
}

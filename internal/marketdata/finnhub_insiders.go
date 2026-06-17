package marketdata

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"insider-earnings-tracker/internal/insiders"
)

type FinnhubInsiderClient struct {
	apiKey string
	client *http.Client
}

type finnhubInsiderResponse struct {
	Data []finnhubInsiderRow `json:"data"`
}

type finnhubInsiderRow struct {
	Symbol           string  `json:"symbol"`
	Name             string  `json:"name"`
	Share            int64   `json:"share"`
	Change           int64   `json:"change"`
	FilingDate       string  `json:"filingDate"`
	TransactionDate  string  `json:"transactionDate"`
	TransactionPrice float64 `json:"transactionPrice"`
	TransactionCode  string  `json:"transactionCode"`
}

func NewFinnhubInsiderClient(apiKey string) *FinnhubInsiderClient {
	return &FinnhubInsiderClient{
		apiKey: strings.TrimSpace(apiKey),
		client: &http.Client{
			Timeout: 15 * time.Second,
		},
	}
}

func (c *FinnhubInsiderClient) FetchTransactions(ctx context.Context, ticker string, from string, to string) ([]insiders.Transaction, error) {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))

	if ticker == "" {
		return nil, fmt.Errorf("ticker is required")
	}

	if c.apiKey == "" {
		return nil, fmt.Errorf("FINNHUB_API_KEY is missing")
	}

	endpoint := "https://finnhub.io/api/v1/stock/insider-transactions"

	values := url.Values{}
	values.Set("symbol", ticker)
	values.Set("from", from)
	values.Set("to", to)
	values.Set("token", c.apiKey)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"?"+values.Encode(), nil)
	if err != nil {
		return nil, err
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("Finnhub insider transactions request failed with status %d", resp.StatusCode)
	}

	var data finnhubInsiderResponse
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return nil, err
	}

	transactions := make([]insiders.Transaction, 0, len(data.Data))

	for _, row := range data.Data {
		symbol := strings.ToUpper(strings.TrimSpace(row.Symbol))
		if symbol != "" && symbol != ticker {
			continue
		}

		name := strings.TrimSpace(row.Name)
		transactionDate := strings.TrimSpace(row.TransactionDate)
		filingDate := strings.TrimSpace(row.FilingDate)

		if name == "" || transactionDate == "" {
			continue
		}

		code := strings.ToUpper(strings.TrimSpace(row.TransactionCode))
		label := insiderTransactionLabel(code, row.Change)

		value := math.Abs(float64(row.Change)) * row.TransactionPrice
		if math.IsNaN(value) || math.IsInf(value, 0) {
			value = 0
		}

		transactions = append(transactions, insiders.Transaction{
			Ticker:           ticker,
			FilingDate:       filingDate,
			TransactionDate:  transactionDate,
			Name:             name,
			TransactionCode:  code,
			TransactionLabel: label,
			Shares:           row.Change,
			Price:            row.TransactionPrice,
			Value:            value,
		})
	}

	sort.SliceStable(transactions, func(i, j int) bool {
		if transactions[i].TransactionDate == transactions[j].TransactionDate {
			return transactions[i].FilingDate > transactions[j].FilingDate
		}

		return transactions[i].TransactionDate > transactions[j].TransactionDate
	})

	if len(transactions) > 20 {
		transactions = transactions[:20]
	}

	return transactions, nil
}

func insiderTransactionLabel(code string, change int64) string {
	switch strings.ToUpper(strings.TrimSpace(code)) {
	case "P":
		return "Buy"
	case "S":
		return "Sale"
	case "A":
		return "Award"
	case "M":
		return "Option exercise"
	case "F":
		return "Tax / withholding"
	case "G":
		return "Gift"
	case "D":
		return "Disposition"
	}

	if change > 0 {
		return "Buy"
	}

	if change < 0 {
		return "Sale"
	}

	return "Transaction"
}

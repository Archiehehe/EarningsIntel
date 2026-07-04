package marketdata

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

type TwelveDataPriceClient struct {
	apiKey string
	client *http.Client
}

type twelveTimeSeriesResponse struct {
	Values  []twelveTimeSeriesValue `json:"values"`
	Status  string                  `json:"status"`
	Code    int                     `json:"code"`
	Message string                  `json:"message"`
}

type twelveTimeSeriesValue struct {
	DateTime string `json:"datetime"`
	Close    string `json:"close"`
}

type PricePoint struct {
	Date  time.Time
	Close float64
}

type ReactionSet struct {
	OneDay   string
	ThreeDay string
	OneWeek  string
}

func NewTwelveDataPriceClient(apiKey string) *TwelveDataPriceClient {
	return &TwelveDataPriceClient{
		apiKey: strings.TrimSpace(apiKey),
		client: &http.Client{
			Timeout: 12 * time.Second,
		},
	}
}

func (c *TwelveDataPriceClient) FetchDailyPrices(ctx context.Context, ticker string) ([]PricePoint, error) {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))

	if ticker == "" {
		return nil, fmt.Errorf("ticker is required")
	}

	if c.apiKey == "" {
		return nil, fmt.Errorf("TWELVE_DATA_API_KEY is missing")
	}

	endpoint := "https://api.twelvedata.com/time_series?symbol=" +
		url.QueryEscape(ticker) +
		"&interval=1day&outputsize=5000&apikey=" +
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
		return nil, fmt.Errorf("Twelve Data request failed with status %d", resp.StatusCode)
	}

	var data twelveTimeSeriesResponse
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return nil, err
	}

	if data.Status == "error" {
		return nil, fmt.Errorf("Twelve Data error: %s", data.Message)
	}

	points := make([]PricePoint, 0, len(data.Values))

	for _, value := range data.Values {
		date, err := time.Parse("2006-01-02", value.DateTime)
		if err != nil {
			continue
		}

		closePrice, err := strconv.ParseFloat(value.Close, 64)
		if err != nil {
			continue
		}

		points = append(points, PricePoint{
			Date:  date,
			Close: closePrice,
		})
	}

	sort.Slice(points, func(i, j int) bool {
		return points[i].Date.Before(points[j].Date)
	})

	return points, nil
}

func CalculateReactions(points []PricePoint, eventDate string) ReactionSet {
	eventTime, err := time.Parse("2006-01-02", eventDate)
	if err != nil {
		return ReactionSet{OneDay: "n/a", ThreeDay: "n/a", OneWeek: "n/a"}
	}

	baseIndex := -1

	for i, point := range points {
		if point.Date.After(eventTime) {
			break
		}

		baseIndex = i
	}

	if baseIndex == -1 {
		return ReactionSet{OneDay: "n/a", ThreeDay: "n/a", OneWeek: "n/a"}
	}

	return ReactionSet{
		OneDay:   reactionAt(points, baseIndex, 1),
		ThreeDay: reactionAt(points, baseIndex, 3),
		OneWeek:  reactionAt(points, baseIndex, 5),
	}
}

func reactionAt(points []PricePoint, baseIndex int, offset int) string {
	targetIndex := baseIndex + offset

	if targetIndex >= len(points) {
		return "n/a"
	}

	baseClose := points[baseIndex].Close
	targetClose := points[targetIndex].Close

	if baseClose == 0 {
		return "n/a"
	}

	change := ((targetClose - baseClose) / baseClose) * 100

	if math.IsNaN(change) || math.IsInf(change, 0) {
		return "n/a"
	}

	return fmt.Sprintf("%+.2f%%", change)
}

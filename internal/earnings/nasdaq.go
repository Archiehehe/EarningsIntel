package earnings

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type NasdaqEarningsResult struct {
	Symbol       string
	CompanyName  string
	EarningsDate *time.Time
	EPSEstimate  *float64
	SourceURL    string
	Found        bool
	Notes        string
}

type NasdaqEarningsClient struct {
	client *http.Client
}

func NewNasdaqEarningsClient() *NasdaqEarningsClient {
	return &NasdaqEarningsClient{
		client: &http.Client{Timeout: 14 * time.Second},
	}
}

func (c *NasdaqEarningsClient) FetchEarnings(ctx context.Context, ticker string) (NasdaqEarningsResult, error) {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))
	if ticker == "" {
		return NasdaqEarningsResult{}, fmt.Errorf("ticker is required")
	}
	if c == nil {
		c = NewNasdaqEarningsClient()
	}
	if c.client == nil {
		c.client = &http.Client{Timeout: 14 * time.Second}
	}

	sourceURL := "https://www.nasdaq.com/market-activity/stocks/" + strings.ToLower(url.PathEscape(ticker)) + "/earnings"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, sourceURL, nil)
	if err != nil {
		return NasdaqEarningsResult{}, err
	}
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	req.Header.Set("Referer", "https://www.nasdaq.com/")
	req.Header.Set("User-Agent", "EarningsIntelStudentProject/1.0 (public Nasdaq earnings page parser; no API keys)")

	resp, err := c.client.Do(req)
	if err != nil {
		return NasdaqEarningsResult{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return NasdaqEarningsResult{}, fmt.Errorf("Nasdaq earnings page request failed: status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return NasdaqEarningsResult{}, err
	}

	result := parseNasdaqEarningsPage(ticker, sourceURL, string(body))
	if !result.Found {
		return result, nil
	}

	return result, nil
}

func (r NasdaqEarningsResult) ToEvent() (Event, bool) {
	if !r.Found || r.EarningsDate == nil {
		return Event{}, false
	}

	estimate := "n/a"
	estimateReported := false
	if r.EPSEstimate != nil {
		estimate = fmt.Sprintf("%.2f", *r.EPSEstimate)
		estimateReported = true
	}

	return Event{
		Ticker:        strings.ToUpper(strings.TrimSpace(r.Symbol)),
		EventDate:     r.EarningsDate.Format("2006-01-02"),
		EPSEstimate:   estimate,
		EPSActual:     "n/a",
		ReactionPct:   "n/a",
		Reaction1DPct: "n/a",
		Reaction3DPct: "n/a",
		Reaction1WPct: "n/a",
		Notes:         epsStateNotesLocal(r.Notes, estimateReported, false),
	}, true
}

func parseNasdaqEarningsPage(ticker string, sourceURL string, body string) NasdaqEarningsResult {
	result := NasdaqEarningsResult{
		Symbol:    ticker,
		SourceURL: sourceURL,
		Notes:     "method=nasdaq_public_parse | source_confidence=estimated | status=ESTIMATED | source_url=" + sourceURL + " | Estimated from Nasdaq public earnings page",
	}

	text := html.UnescapeString(body)
	result.CompanyName = parseNasdaqCompanyName(ticker, text)
	if date, ok := parseNasdaqDate(text); ok {
		result.EarningsDate = &date
		result.Found = true
	}
	if eps, ok := parseNasdaqEPSEstimate(text); ok {
		result.EPSEstimate = &eps
	}

	return result
}

func parseNasdaqCompanyName(ticker string, text string) string {
	patterns := []*regexp.Regexp{
		regexp.MustCompile(`(?is)<h1[^>]*>\s*([^<]*\(` + regexp.QuoteMeta(ticker) + `\)[^<]*)</h1>`),
		regexp.MustCompile(`(?is)<title>\s*([^|<]+?)\s*(?:\||</title>)`),
	}
	for _, pattern := range patterns {
		if match := pattern.FindStringSubmatch(text); len(match) > 1 {
			value := cleanNasdaqText(match[1])
			value = strings.TrimSuffix(value, "Earnings Report Date")
			value = strings.TrimSpace(value)
			if value != "" {
				return value
			}
		}
	}
	return ""
}

func parseNasdaqDate(text string) (time.Time, bool) {
	keys := []string{
		`earningsDate`,
		`earnings_date`,
		`earningsAnnouncement`,
		`earningsAnnouncementDate`,
		`reportDate`,
		`nextEarningsDate`,
		`nextReportDate`,
	}

	for _, key := range keys {
		pattern := regexp.MustCompile(`(?i)"` + key + `"\s*:\s*"([^"]+)"`)
		for _, match := range pattern.FindAllStringSubmatch(text, -1) {
			if parsed, ok := parseNasdaqDateValue(match[1]); ok {
				return parsed, true
			}
		}
	}

	contextPatterns := []*regexp.Regexp{
		regexp.MustCompile(`(?is)Earnings Date.{0,800}?((?:Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Sept|Oct|Nov|Dec)[a-z]*\.?\s+\d{1,2},\s+\d{4})`),
		regexp.MustCompile(`(?is)Earnings Date.{0,800}?(\d{4}-\d{2}-\d{2})`),
		regexp.MustCompile(`(?is)Earnings Date.{0,800}?(\d{1,2}/\d{1,2}/\d{4})`),
	}
	for _, pattern := range contextPatterns {
		if match := pattern.FindStringSubmatch(text); len(match) > 1 {
			if parsed, ok := parseNasdaqDateValue(match[1]); ok {
				return parsed, true
			}
		}
	}

	return time.Time{}, false
}

func parseNasdaqDateValue(value string) (time.Time, bool) {
	value = cleanNasdaqText(value)
	if value == "" || strings.Contains(strings.ToLower(value), "not available") {
		return time.Time{}, false
	}
	value = strings.TrimSuffix(value, " ET")
	value = strings.TrimSpace(value)

	layouts := []string{
		"2006-01-02",
		"1/2/2006",
		"01/02/2006",
		"Jan 2, 2006",
		"January 2, 2006",
		"Feb 2, 2006",
		"February 2, 2006",
		"Mar 2, 2006",
		"March 2, 2006",
		"Apr 2, 2006",
		"April 2, 2006",
		"May 2, 2006",
		"Jun 2, 2006",
		"June 2, 2006",
		"Jul 2, 2006",
		"July 2, 2006",
		"Aug 2, 2006",
		"August 2, 2006",
		"Sep 2, 2006",
		"Sept 2, 2006",
		"September 2, 2006",
		"Oct 2, 2006",
		"October 2, 2006",
		"Nov 2, 2006",
		"November 2, 2006",
		"Dec 2, 2006",
		"December 2, 2006",
		time.RFC3339,
		time.RFC3339Nano,
	}
	for _, layout := range layouts {
		parsed, err := time.Parse(layout, value)
		if err == nil {
			return parsed, true
		}
	}

	return time.Time{}, false
}

func parseNasdaqEPSEstimate(text string) (float64, bool) {
	patterns := []*regexp.Regexp{
		regexp.MustCompile(`(?i)"(?:epsForecast|epsEstimate|estimatedEPS|consensusEPS|estimate)"\s*:\s*"?\$?(-?\d+(?:\.\d+)?)`),
		regexp.MustCompile(`(?is)Estimated EPS.{0,200}?\$?(-?\d+(?:\.\d+)?)`),
	}

	for _, pattern := range patterns {
		for _, match := range pattern.FindAllStringSubmatch(text, -1) {
			parsed, err := strconv.ParseFloat(strings.TrimSpace(match[1]), 64)
			if err == nil {
				return parsed, true
			}
		}
	}

	return 0, false
}

func cleanNasdaqText(value string) string {
	value = html.UnescapeString(value)
	value = strings.ReplaceAll(value, `\u002F`, "/")
	value = strings.ReplaceAll(value, `\/`, "/")
	value = strings.ReplaceAll(value, `\u0026`, "&")
	value = strings.ReplaceAll(value, "\u00a0", " ")

	var decoded string
	if err := json.Unmarshal([]byte(`"`+strings.ReplaceAll(value, `"`, `\"`)+`"`), &decoded); err == nil {
		value = decoded
	}

	space := regexp.MustCompile(`\s+`)
	return strings.TrimSpace(space.ReplaceAllString(value, " "))
}

func epsStateNotesLocal(notes string, estimateReported bool, actualReported bool) string {
	parts := []string{strings.TrimSpace(notes)}
	if estimateReported {
		parts = append(parts, "eps estimate reported")
	}
	if actualReported {
		parts = append(parts, "eps actual reported")
	}
	return strings.Join(nonEmptyStrings(parts), " | ")
}

func nonEmptyStrings(values []string) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			out = append(out, value)
		}
	}
	return out
}

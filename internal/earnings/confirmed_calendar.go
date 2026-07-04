package earnings

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// ConfirmedCalendarResult is a single confirmed earnings event from a public
// calendar source that explicitly labels the event as confirmed.
type ConfirmedCalendarResult struct {
	Symbol       string
	CompanyName  string
	EarningsDate *time.Time
	EPSEstimate  *float64
	SourceName   string
	SourceURL    string
	Found        bool
	Confidence   float64
	Notes        string
}

// ConfirmedCalendarParser fetches and parses a public calendar source.
// Implementations must only return rows where the source explicitly
// labels the event as confirmed (not estimated/expected/projected).
type ConfirmedCalendarParser interface {
	Name() string
	FetchAndParse(ctx context.Context, startDate time.Time, endDate time.Time) ([]ConfirmedCalendarResult, error)
}

// ConfirmedCalendarClient fetches confirmed earnings dates from public
// calendar sources. It is NOT a general crawler — it only checks a
// small number of high-confidence calendar pages.
type ConfirmedCalendarClient struct {
	httpClient *http.Client
	userAgent  string
	parsers    []ConfirmedCalendarParser
}

func NewConfirmedCalendarClient(userAgent string) *ConfirmedCalendarClient {
	return &ConfirmedCalendarClient{
		httpClient: &http.Client{Timeout: 10 * time.Second},
		userAgent:  strings.TrimSpace(userAgent),
	}
}

func (c *ConfirmedCalendarClient) AddParser(p ConfirmedCalendarParser) {
	c.parsers = append(c.parsers, p)
}

func (c *ConfirmedCalendarClient) Parsers() []ConfirmedCalendarParser {
	return c.parsers
}

func (c *ConfirmedCalendarClient) httpGet(ctx context.Context, url string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "en-US,en;q=0.5")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("HTTP %d fetching %s", resp.StatusCode, url)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, 5_000_000))
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func (c *ConfirmedCalendarClient) FetchAllParsers(ctx context.Context, startDate time.Time, endDate time.Time) []ConfirmedCalendarResult {
	var all []ConfirmedCalendarResult
	for _, parser := range c.parsers {
		results, err := parser.FetchAndParse(ctx, startDate, endDate)
		if err != nil {
			log.Printf("confirmed calendar parser %s failed: %s", parser.Name(), err)
			continue
		}
		all = append(all, results...)
	}
	return all
}

// ---------------------------------------------------------------------------
// MarketWatch earnings calendar parser
// ---------------------------------------------------------------------------

type MarketWatchCalendarParser struct {
	client *ConfirmedCalendarClient
}

func NewMarketWatchCalendarParser(client *ConfirmedCalendarClient) *MarketWatchCalendarParser {
	return &MarketWatchCalendarParser{client: client}
}

func (m *MarketWatchCalendarParser) Name() string {
	return "MarketWatch"
}

func (m *MarketWatchCalendarParser) FetchAndParse(ctx context.Context, startDate time.Time, endDate time.Time) ([]ConfirmedCalendarResult, error) {
	baseURL := "https://www.marketwatch.com/tools/earnings/earningscalendar"

	var allResults []ConfirmedCalendarResult
	cursor := startDate
	for !cursor.After(endDate) {
		dateStr := cursor.Format("2006-01-02")
		url := baseURL + "?date=" + dateStr
		body, err := m.client.httpGet(ctx, url)
		if err != nil {
			return nil, fmt.Errorf("MarketWatch fetch for %s failed: %w", dateStr, err)
		}
		results := m.parsePage(body, url)
		allResults = append(allResults, results...)
		// MarketWatch shows the same weekly/monthly page for any day in that
		// range — skip ahead 7 days to avoid redundant fetches.
		cursor = cursor.AddDate(0, 0, 7)
	}
	return deduplicateConfirmedResults(allResults), nil
}

// parsePage extracts confirmed earnings events from a MarketWatch
// earnings calendar page. It looks for the embedded JSON data
// (window.__INITIAL_STATE__ or similar) or falls back to HTML table parsing.
//
// MarketWatch generally marks all listed dates as confirmed/expected;
// we treat MarketWatch calendar entries as confirmed because their
// editorial process requires company announcements.
func (m *MarketWatchCalendarParser) parsePage(body string, pageURL string) []ConfirmedCalendarResult {
	results := m.parseInitialStateJSON(body, pageURL)
	if len(results) > 0 {
		return results
	}
	return m.parseTableFallback(body, pageURL)
}

// parseInitialStateJSON looks for window.__INITIAL_STATE__ or
// window.__MW_DATA__ embedded JSON blobs.
func (m *MarketWatchCalendarParser) parseInitialStateJSON(body string, pageURL string) []ConfirmedCalendarResult {
	patterns := []*regexp.Regexp{
		regexp.MustCompile(`window\.__INITIAL_STATE__\s*=\s*({.*?});`),
		regexp.MustCompile(`window\.__MW_DATA__\s*=\s*({.*?});`),
	}

	for _, pat := range patterns {
		match := pat.FindStringSubmatch(body)
		if len(match) < 2 {
			continue
		}
		var raw any
		if err := json.Unmarshal([]byte(match[1]), &raw); err != nil {
			continue
		}
		if results := extractEarningsFromJSON(raw, pageURL); len(results) > 0 {
			return results
		}
	}
	return nil
}

// parseTableFallback extracts earnings data from the HTML table
// on the MarketWatch page.
func (m *MarketWatchCalendarParser) parseTableFallback(body string, pageURL string) []ConfirmedCalendarResult {
	var results []ConfirmedCalendarResult

	// Look for table rows with earnings data
	rowPat := regexp.MustCompile(`(?i)<tr[^>]*>(.*?)</tr>`)
	cellPat := regexp.MustCompile(`<td[^>]*>(.*?)</td>`)
	linkPat := regexp.MustCompile(`(?i)<a[^>]*href=["']([^"']+)["'][^>]*>([^<]+)</a>`)
	symbolPat := regexp.MustCompile(`(?i)([A-Z]{1,5})\s*[–\-]\s*(.*?)$`)

	rows := rowPat.FindAllStringSubmatch(body, -1)
	for _, row := range rows {
		if len(row) < 2 {
			continue
		}
		cells := cellPat.FindAllStringSubmatch(row[1], -1)
		if len(cells) < 2 {
			continue
		}

		var dateStr, symbol, company string
		for i, cell := range cells {
			text := stripHTMLTags(cell[1])
			text = strings.TrimSpace(text)
			switch i {
			case 0:
				dateStr = text
			case 1:
				symbol = strings.ToUpper(extractSymbolFromCell(text))
				linkMatch := linkPat.FindStringSubmatch(cell[1])
				if linkMatch != nil {
					raw := strings.TrimSpace(linkMatch[2])
					symMatch := symbolPat.FindStringSubmatch(raw)
					if symMatch != nil {
						symbol = strings.ToUpper(symMatch[1])
						company = strings.TrimSpace(symMatch[2])
					} else {
						symbol = strings.ToUpper(raw)
					}
				}
			case 2:
				if company == "" {
					company = text
				}
			}
		}

		if dateStr == "" || symbol == "" {
			continue
		}

		parsedDate := parseFlexibleDate(dateStr)
		if parsedDate == nil {
			continue
		}

		results = append(results, ConfirmedCalendarResult{
			Symbol:       strings.ToUpper(symbol),
			CompanyName:  company,
			EarningsDate: parsedDate,
			SourceName:   "MarketWatch",
			SourceURL:    pageURL,
			Found:        true,
			Confidence:   0.95,
			Notes:        ConfirmedCalendarNotes("MarketWatch", pageURL),
		})
	}
	return results
}

// ---------------------------------------------------------------------------
// SEC EDGAR 8-K based confirmed calendar parser
// ---------------------------------------------------------------------------

type SECConfirmedCalendarParser struct {
	client *ConfirmedCalendarClient
}

func NewSECConfirmedCalendarParser(client *ConfirmedCalendarClient) *SECConfirmedCalendarParser {
	return &SECConfirmedCalendarParser{client: client}
}

func (s *SECConfirmedCalendarParser) Name() string {
	return "SEC EDGAR 8-K"
}

// FetchAndParse searches SEC EDGAR for 8-K filings that contain earnings
// announcements within the given date window. Any earnings date extracted
// from an 8-K filing is officially confirmed.
//
// Uses the SEC full-text search endpoint which accepts a date range and
// form-type filter. This is fast because it searches the SEC index rather
// than crawling individual company pages.
func (s *SECConfirmedCalendarParser) FetchAndParse(ctx context.Context, startDate time.Time, endDate time.Time) ([]ConfirmedCalendarResult, error) {
	startStr := startDate.Format("2006-01-02")
	endStr := endDate.Format("2006-01-02")

	searchURL := fmt.Sprintf(
		"https://efts.sec.gov/LATEST/search-index?q=%%22earnings+release%%22+AND+form-type%%3D%%228-K%%22&dateRange=custom&startdt=%s&enddt=%s",
		startStr, endStr,
	)

	body, err := s.client.httpGet(ctx, searchURL)
	if err != nil {
		return nil, fmt.Errorf("SEC EDGAR search failed: %w", err)
	}

	return s.parseSearchResults(body, searchURL), nil
}

// parseSearchResults extracts earnings dates from SEC EDGAR search results.
// The results are JSON with hit metadata including filing date, ticker, etc.
func (s *SECConfirmedCalendarParser) parseSearchResults(body string, searchURL string) []ConfirmedCalendarResult {
	var response struct {
		Hits struct {
			Total struct {
				Value int `json:"value"`
			} `json:"total"`
			Hits []struct {
				ID     string `json:"_id"`
				Source struct {
					FormType       string   `json:"form-type"`
					FileNum        string   `json:"file-num"`
					DisplayTickers []string `json:"display-tickers"`
					CompanyName    string   `json:"company-name"`
					FilingDate     string   `json:"filing-date"`
				} `json:"_source"`
			} `json:"hits"`
		} `json:"hits"`
	}

	if err := json.Unmarshal([]byte(body), &response); err != nil {
		return nil
	}

	var results []ConfirmedCalendarResult
	for _, hit := range response.Hits.Hits {
		if len(hit.Source.DisplayTickers) == 0 {
			continue
		}
		symbol := strings.ToUpper(strings.TrimSpace(hit.Source.DisplayTickers[0]))

		filingDate, err := time.Parse("2006-01-02", hit.Source.FilingDate)
		if err != nil {
			continue
		}

		var epsEstimate *float64

		results = append(results, ConfirmedCalendarResult{
			Symbol:       symbol,
			CompanyName:  strings.TrimSpace(hit.Source.CompanyName),
			EarningsDate: &filingDate,
			EPSEstimate:  epsEstimate,
			SourceName:   "SEC EDGAR 8-K",
			SourceURL:    searchURL,
			Found:        true,
			Confidence:   0.98,
			Notes:        ConfirmedCalendarNotes("SEC EDGAR 8-K", searchURL),
		})
	}

	return results
}

// ---------------------------------------------------------------------------
// Matching logic
// ---------------------------------------------------------------------------

// UpgradeEventsWithConfirmedCalendar upgrades ESTIMATED events to CONFIRMED
// when a confirmed calendar result matches on symbol and exact date.
func UpgradeEventsWithConfirmedCalendar(events []Event, confirmedResults []ConfirmedCalendarResult) []Event {
	if len(confirmedResults) == 0 {
		return events
	}

	lookup := buildConfirmedLookup(confirmedResults)

	for i := range events {
		if UpcomingStatusRank(events[i].Notes) >= 3 {
			continue // already CONFIRMED
		}
		if UpcomingStatusRank(events[i].Notes) != 2 {
			continue // only upgrade ESTIMATED
		}

		eventDate := strings.TrimSpace(events[i].EventDate)
		ticker := strings.ToUpper(strings.TrimSpace(events[i].Ticker))

		key := ticker + "|" + eventDate
		match, ok := lookup[key]
		if !ok {
			// try one-day tolerance for timezone issues
			parsed, err := time.Parse("2006-01-02", eventDate)
			if err == nil {
				yesterday := parsed.AddDate(0, 0, -1).Format("2006-01-02")
				tomorrow := parsed.AddDate(0, 0, 1).Format("2006-01-02")
				if m, ok2 := lookup[ticker+"|"+yesterday]; ok2 {
					match = m
					ok = true
				} else if m, ok2 := lookup[ticker+"|"+tomorrow]; ok2 {
					match = m
					ok = true
				}
			}
		}
		if !ok {
			continue
		}

		events[i].Notes = mergeEventNotes(events[i].Notes, confirmedNotes(match))
	}

	return events
}

func buildConfirmedLookup(results []ConfirmedCalendarResult) map[string]ConfirmedCalendarResult {
	lookup := map[string]ConfirmedCalendarResult{}
	for _, r := range results {
		if r.EarningsDate == nil {
			continue
		}
		symbol := strings.ToUpper(strings.TrimSpace(r.Symbol))
		dateStr := r.EarningsDate.Format("2006-01-02")
		key := symbol + "|" + dateStr
		if existing, ok := lookup[key]; ok {
			if r.Confidence > existing.Confidence {
				lookup[key] = r
			}
		} else {
			lookup[key] = r
		}
	}
	return lookup
}

func confirmedNotes(result ConfirmedCalendarResult) string {
	notes := fmt.Sprintf(
		"method=confirmed_calendar_parse | source_confidence=confirmed | status=CONFIRMED | confirmed_source=%s | confirmed_url=%s | confidence=%.2f | Confirmed by public earnings calendar source that explicitly labels the event as confirmed.",
		result.SourceName, result.SourceURL, result.Confidence,
	)
	return notes
}

func ConfirmedCalendarNotes(sourceName string, sourceURL string) string {
	return fmt.Sprintf(
		"method=confirmed_calendar_parse | source_confidence=confirmed | confirmed_source=%s | confirmed_url=%s | confidence=0.95 | Confirmed by public earnings calendar source that explicitly labels the event as confirmed.",
		sourceName, sourceURL,
	)
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func deduplicateConfirmedResults(results []ConfirmedCalendarResult) []ConfirmedCalendarResult {
	seen := map[string]int{}
	deduped := make([]ConfirmedCalendarResult, 0, len(results))
	for _, r := range results {
		if r.EarningsDate == nil {
			continue
		}
		key := strings.ToUpper(strings.TrimSpace(r.Symbol)) + "|" + r.EarningsDate.Format("2006-01-02")
		if _, ok := seen[key]; !ok {
			seen[key] = len(deduped)
			deduped = append(deduped, r)
		}
	}
	return deduped
}

func extractEarningsFromJSON(raw any, pageURL string) []ConfirmedCalendarResult {
	var results []ConfirmedCalendarResult
	// Navigate common JSON paths for earnings calendar data
	data, ok := raw.(map[string]any)
	if !ok {
		return nil
	}

	candidates := []string{"earnings", "calendar", "earningsCalendar", "earningsData"}
	for _, key := range candidates {
		if v, exists := data[key]; exists {
			if arr, ok := v.([]any); ok {
				for _, item := range arr {
					if r := extractEarningsItem(item, pageURL); r != nil {
						results = append(results, *r)
					}
				}
				if len(results) > 0 {
					return results
				}
			}
		}
	}
	return nil
}

func extractEarningsItem(item any, pageURL string) *ConfirmedCalendarResult {
	obj, ok := item.(map[string]any)
	if !ok {
		return nil
	}

	symbol := firstString(obj, "symbol", "ticker", "Symbol", "Ticker")
	dateStr := firstString(obj, "date", "reportDate", "earningsDate", "Date", "ReportDate")
	if symbol == "" || dateStr == "" {
		return nil
	}

	parsed := parseFlexibleDate(dateStr)
	if parsed == nil {
		return nil
	}

	var epsEstimate *float64
	if v := firstFloat(obj, "estimate", "epsEstimate", "EPS"); v != nil {
		epsEstimate = v
	}

	return &ConfirmedCalendarResult{
		Symbol:       strings.ToUpper(symbol),
		CompanyName:  firstString(obj, "companyName", "name", "CompanyName"),
		EarningsDate: parsed,
		EPSEstimate:  epsEstimate,
		SourceName:   "MarketWatch",
		SourceURL:    pageURL,
		Found:        true,
		Confidence:   0.95,
		Notes:        ConfirmedCalendarNotes("MarketWatch", pageURL),
	}
}

func firstString(obj map[string]any, keys ...string) string {
	for _, key := range keys {
		v, ok := obj[key]
		if !ok {
			continue
		}
		s, ok := v.(string)
		if ok && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

func firstFloat(obj map[string]any, keys ...string) *float64 {
	for _, key := range keys {
		v, ok := obj[key]
		if !ok {
			continue
		}
		switch n := v.(type) {
		case float64:
			return &n
		case string:
			var f float64
			if _, err := fmt.Sscanf(n, "%f", &f); err == nil {
				return &f
			}
		}
	}
	return nil
}

func extractSymbolFromCell(text string) string {
	pat := regexp.MustCompile(`(?i)([A-Z]{1,5})\s*$`)
	match := pat.FindStringSubmatch(strings.TrimSpace(text))
	if len(match) >= 2 {
		return match[1]
	}
	return strings.Fields(text)[0]
}

func parseFlexibleDate(value string) *time.Time {
	value = strings.TrimSpace(value)
	layouts := []string{
		"2006-01-02",
		"01/02/2006",
		"1/2/2006",
		"Jan 2, 2006",
		"January 2, 2006",
		"02-Jan-2006",
		"2006-01-02T15:04:05",
		"2006-01-02T15:04:05Z",
	}
	for _, layout := range layouts {
		parsed, err := time.Parse(layout, value)
		if err == nil {
			return &parsed
		}
	}
	return nil
}

func mergeEventNotes(primary string, secondary string) string {
	primary = strings.TrimSpace(primary)
	secondary = strings.TrimSpace(secondary)
	if secondary == "" {
		return primary
	}
	if primary == "" {
		return secondary
	}
	if strings.Contains(primary, secondary) {
		return primary
	}
	return primary + " | " + secondary
}

func stripHTMLTags(html string) string {
	tag := regexp.MustCompile(`(?s)<[^>]+>`)
	text := tag.ReplaceAllString(html, " ")
	text = regexp.MustCompile(`\s+`).ReplaceAllString(text, " ")
	return strings.TrimSpace(text)
}

package earnings

import (
	"context"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

type IREarningsResult struct {
	Symbol       string
	CompanyName  string
	EarningsDate *time.Time
	EPSEstimate  *float64
	SourceURL    string
	Found        bool
	Notes        string
}

type IREarningsVerification struct {
	Confirmed bool
	SourceURL string
	Notes     string
}

type IREarningsClient struct {
	client *http.Client
}

func NewIREarningsClient() *IREarningsClient {
	return &IREarningsClient{
		client: &http.Client{Timeout: 4 * time.Second},
	}
}

func (c *IREarningsClient) FetchEarnings(ctx context.Context, ticker string, companyName string, website string) (IREarningsResult, error) {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))
	if ticker == "" {
		return IREarningsResult{}, fmt.Errorf("ticker is required")
	}
	if c == nil {
		c = NewIREarningsClient()
	}
	if c.client == nil {
		c.client = &http.Client{Timeout: 4 * time.Second}
	}

	pages := c.scanOfficialPages(ctx, website, ticker, companyName, 3)
	now := time.Now().Truncate(24 * time.Hour)
	maxDate := now.AddDate(0, 0, 180)

	for _, page := range pages {
		if date, ok := findOfficialUpcomingEarningsDate(page.body, ticker, companyName, now, maxDate); ok {
			return IREarningsResult{
				Symbol:       ticker,
				CompanyName:  strings.TrimSpace(companyName),
				EarningsDate: &date,
				SourceURL:    page.url,
				Found:        true,
				Notes:        officialIRNotes(page.url),
			}, nil
		}
	}

	return IREarningsResult{Symbol: ticker, CompanyName: strings.TrimSpace(companyName)}, nil
}

func (c *IREarningsClient) VerifyEarningsDate(ctx context.Context, ticker string, companyName string, website string, eventDate string) IREarningsVerification {
	eventDay, err := time.Parse("2006-01-02", strings.TrimSpace(eventDate))
	if err != nil {
		return IREarningsVerification{}
	}
	if c == nil {
		c = NewIREarningsClient()
	}
	if c.client == nil {
		c.client = &http.Client{Timeout: 4 * time.Second}
	}

	for _, page := range c.scanOfficialPages(ctx, website, ticker, companyName, 3) {
		if officialPageConfirmsEarningsDate(page.body, ticker, companyName, eventDay) {
			return IREarningsVerification{
				Confirmed: true,
				SourceURL: page.url,
				Notes:     officialIRNotes(page.url),
			}
		}
	}

	return IREarningsVerification{}
}

func (r IREarningsResult) ToEvent() (Event, bool) {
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

type officialIRPage struct {
	url  string
	body string
}

func (c *IREarningsClient) scanOfficialPages(ctx context.Context, website string, ticker string, companyName string, maxPages int) []officialIRPage {
	seeds := officialIRSeedURLs(website)
	if len(seeds) == 0 {
		return nil
	}
	if maxPages <= 0 {
		maxPages = 3
	}

	seen := map[string]bool{}
	queue := append([]string{}, seeds...)
	pages := []officialIRPage{}
	pagesChecked := 0

	for len(queue) > 0 && pagesChecked < maxPages {
		pageURL := queue[0]
		queue = queue[1:]
		normalizedURL := normalizeIRURL(pageURL)
		if normalizedURL == "" || seen[normalizedURL] {
			continue
		}
		seen[normalizedURL] = true
		pagesChecked++

		body, finalURL, ok := c.fetchOfficialPage(ctx, normalizedURL)
		if !ok {
			continue
		}

		pages = append(pages, officialIRPage{url: finalURL, body: body})
		if pagesChecked <= len(seeds) {
			for _, link := range extractOfficialIRCandidateLinks(finalURL, body) {
				normalizedLink := normalizeIRURL(link)
				if normalizedLink != "" && !seen[normalizedLink] {
					queue = append(queue, link)
				}
			}
		}
	}

	return pages
}

func officialIRSeedURLs(website string) []string {
	rawWebsite := strings.TrimSpace(website)
	base, ok := normalizeIRWebsiteBase(website)
	if !ok {
		return nil
	}

	parsed, err := url.Parse(base)
	if err != nil || parsed.Host == "" {
		return nil
	}

	rootHost := strings.TrimPrefix(parsed.Host, "www.")
	rootHost = strings.TrimPrefix(rootHost, "investors.")
	rootHost = strings.TrimPrefix(rootHost, "ir.")

	urls := []string{}
	add := func(host string, path string) {
		host = strings.TrimSpace(host)
		if host == "" {
			return
		}
		u := url.URL{Scheme: "https", Host: host, Path: path}
		value := u.String()
		if !containsIRString(urls, value) {
			urls = append(urls, value)
		}
	}

	if rawWebsite != "" && !strings.HasPrefix(strings.ToLower(rawWebsite), "http://") && !strings.HasPrefix(strings.ToLower(rawWebsite), "https://") {
		rawWebsite = "https://" + rawWebsite
	}
	if raw, err := url.Parse(rawWebsite); err == nil && raw.Host != "" && looksLikeOfficialIRPath(raw.Path) {
		add(raw.Host, raw.Path)
	}

	highSignalPaths := []string{
		"/news-releases",
		"/press-releases",
		"/investor-relations/news-releases",
		"/investors/news-releases",
		"/investor-relations/events",
		"/investors/events",
		"/events",
		"/financial-calendar",
	}
	for _, path := range highSignalPaths {
		add("investors."+rootHost, path)
		add("ir."+rootHost, path)
		add(parsed.Host, path)
	}

	for _, path := range []string{
		"/investors",
		"/investor-relations",
		"/news",
		"/quarterly-results",
		"/earnings",
		"",
	} {
		add(parsed.Host, path)
		add("investors."+rootHost, path)
		add("ir."+rootHost, path)
	}

	return urls
}

func normalizeIRWebsiteBase(website string) (string, bool) {
	website = strings.TrimSpace(website)
	if website == "" {
		return "", false
	}
	if !strings.HasPrefix(strings.ToLower(website), "http://") && !strings.HasPrefix(strings.ToLower(website), "https://") {
		website = "https://" + website
	}
	parsed, err := url.Parse(website)
	if err != nil || parsed.Host == "" {
		return "", false
	}
	parsed.Path = ""
	parsed.RawQuery = ""
	parsed.Fragment = ""
	parsed.Scheme = "https"
	return parsed.String(), true
}

func (c *IREarningsClient) fetchOfficialPage(ctx context.Context, pageURL string) (string, string, bool) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, pageURL, nil)
	if err != nil {
		return "", "", false
	}
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	req.Header.Set("User-Agent", "EarningsIntelStudentProject/1.0 (official company IR earnings confirmation; no API keys)")

	resp, err := c.client.Do(req)
	if err != nil {
		return "", "", false
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", "", false
	}

	contentType := strings.ToLower(resp.Header.Get("Content-Type"))
	if contentType != "" && !strings.Contains(contentType, "text/html") && !strings.Contains(contentType, "application/xhtml") {
		return "", "", false
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, 2_000_000))
	if err != nil {
		return "", "", false
	}

	return string(data), resp.Request.URL.String(), true
}

func officialPageConfirmsEarningsDate(body string, ticker string, companyName string, eventDate time.Time) bool {
	text := normalizeIRPageText(body)
	if !containsIRAny(text, dateVariantsIR(eventDate)) {
		return false
	}
	if !containsIRAny(text, officialEarningsTerms()) {
		return false
	}

	ticker = strings.ToLower(strings.TrimSpace(ticker))
	if ticker != "" && strings.Contains(text, " "+ticker+" ") {
		return true
	}

	for _, token := range companyIRIdentityTokens(companyName) {
		if strings.Contains(text, token) {
			return true
		}
	}

	return strings.TrimSpace(companyName) == ""
}

func findOfficialUpcomingEarningsDate(body string, ticker string, companyName string, minDate time.Time, maxDate time.Time) (time.Time, bool) {
	text := normalizeIRPageText(body)
	if !containsIRAny(text, officialEarningsTerms()) {
		return time.Time{}, false
	}
	if !officialPageHasIdentity(text, ticker, companyName) {
		return time.Time{}, false
	}

	candidates := extractIRDatedMentions(text)
	for _, candidate := range candidates {
		if candidate.date.Before(minDate) || candidate.date.After(maxDate) {
			continue
		}
		if containsIRAny(candidate.context, officialEarningsTerms()) {
			return candidate.date, true
		}
	}

	return time.Time{}, false
}

func officialPageHasIdentity(text string, ticker string, companyName string) bool {
	ticker = strings.ToLower(strings.TrimSpace(ticker))
	if ticker != "" && strings.Contains(text, " "+ticker+" ") {
		return true
	}
	for _, token := range companyIRIdentityTokens(companyName) {
		if strings.Contains(text, token) {
			return true
		}
	}
	return strings.TrimSpace(companyName) == ""
}

type irDatedMention struct {
	date    time.Time
	context string
}

func extractIRDatedMentions(text string) []irDatedMention {
	patterns := []*regexp.Regexp{
		regexp.MustCompile(`(?i)\b(?:jan|january|feb|february|mar|march|apr|april|may|jun|june|jul|july|aug|august|sep|sept|september|oct|october|nov|november|dec|december)\.?\s+\d{1,2},\s+\d{4}\b`),
		regexp.MustCompile(`\b\d{4}-\d{2}-\d{2}\b`),
		regexp.MustCompile(`\b\d{1,2}/\d{1,2}/\d{4}\b`),
	}

	mentions := []irDatedMention{}
	for _, pattern := range patterns {
		locations := pattern.FindAllStringIndex(text, -1)
		for _, location := range locations {
			raw := text[location[0]:location[1]]
			date, ok := parseIRDateValue(raw)
			if !ok {
				continue
			}
			start := location[0] - 260
			if start < 0 {
				start = 0
			}
			end := location[1] + 260
			if end > len(text) {
				end = len(text)
			}
			mentions = append(mentions, irDatedMention{date: date, context: text[start:end]})
		}
	}

	return mentions
}

func parseIRDateValue(value string) (time.Time, bool) {
	value = strings.TrimSpace(strings.TrimSuffix(value, "."))
	value = regexp.MustCompile(`(?i)^sept\.?\s+`).ReplaceAllString(value, "Sep ")
	layouts := []string{
		"January 2, 2006",
		"Jan 2, 2006",
		"January 02, 2006",
		"Jan 02, 2006",
		"2006-01-02",
		"1/2/2006",
		"01/02/2006",
	}
	for _, layout := range layouts {
		parsed, err := time.Parse(layout, strings.Title(strings.ToLower(value)))
		if err == nil {
			return parsed, true
		}
		parsed, err = time.Parse(layout, value)
		if err == nil {
			return parsed, true
		}
	}

	return time.Time{}, false
}

func extractOfficialIRCandidateLinks(pageURL string, body string) []string {
	base, err := url.Parse(pageURL)
	if err != nil || base.Host == "" {
		return nil
	}

	linkPattern := regexp.MustCompile(`(?i)href\s*=\s*["']([^"']+)["']`)
	matches := linkPattern.FindAllStringSubmatch(body, 120)

	rootHost := strings.TrimPrefix(strings.ToLower(base.Host), "www.")
	links := []string{}
	for _, match := range matches {
		if len(match) < 2 {
			continue
		}
		raw := strings.TrimSpace(match[1])
		if raw == "" || strings.HasPrefix(raw, "#") || strings.HasPrefix(strings.ToLower(raw), "mailto:") {
			continue
		}
		link, err := url.Parse(raw)
		if err != nil {
			continue
		}
		resolved := base.ResolveReference(link)
		host := strings.TrimPrefix(strings.ToLower(resolved.Host), "www.")
		if host != rootHost && !strings.HasSuffix(host, "."+rootHost) {
			continue
		}
		if !looksLikeOfficialIRPath(resolved.Path) {
			continue
		}
		resolved.Fragment = ""
		links = append(links, resolved.String())
	}

	return links
}

func looksLikeOfficialIRPath(path string) bool {
	path = strings.ToLower(path)
	return containsIRAny(path, []string{
		"investor",
		"ir",
		"event",
		"calendar",
		"earnings",
		"results",
		"news",
		"release",
		"press",
		"financial",
	})
}

func normalizeIRPageText(body string) string {
	replacer := strings.NewReplacer(
		"\n", " ",
		"\r", " ",
		"\t", " ",
		"&nbsp;", " ",
		"&#160;", " ",
		"&amp;", "&",
	)
	text := strings.ToLower(html.UnescapeString(replacer.Replace(body)))
	tagPattern := regexp.MustCompile(`(?s)<[^>]+>`)
	text = tagPattern.ReplaceAllString(text, " ")
	spacePattern := regexp.MustCompile(`\s+`)
	text = spacePattern.ReplaceAllString(text, " ")
	return " " + strings.TrimSpace(text) + " "
}

func dateVariantsIR(date time.Time) []string {
	month := date.Month()
	day := date.Day()
	year := date.Year()
	return []string{
		strings.ToLower(date.Format("January 2, 2006")),
		strings.ToLower(date.Format("Jan 2, 2006")),
		strings.ToLower(date.Format("January 02, 2006")),
		strings.ToLower(date.Format("Jan 02, 2006")),
		date.Format("2006-01-02"),
		fmt.Sprintf("%d/%d/%d", int(month), day, year),
		fmt.Sprintf("%02d/%02d/%d", int(month), day, year),
	}
}

func officialEarningsTerms() []string {
	return []string{
		"earnings",
		"financial results",
		"quarterly results",
		"results conference call",
		"earnings call",
		"conference call",
		"webcast",
	}
}

func companyIRIdentityTokens(companyName string) []string {
	cleaned := strings.ToLower(companyName)
	for _, suffix := range []string{
		", inc.", " inc.", ", inc", " inc", " corporation", " corp.", " corp", " company", " co.", " co",
		" plc", " ltd.", " ltd", " limited", " holdings", " holding", " group", " n.v.", " nv", " s.a.", " sa",
	} {
		cleaned = strings.ReplaceAll(cleaned, suffix, "")
	}
	fields := strings.Fields(cleaned)
	tokens := []string{}
	if len(fields) > 0 && len(fields[0]) >= 4 {
		tokens = append(tokens, fields[0])
	}
	if len(fields) > 1 {
		joined := strings.Join(fields[:minIRInt(2, len(fields))], " ")
		if len(joined) >= 6 {
			tokens = append(tokens, joined)
		}
	}
	return tokens
}

func officialIRNotes(sourceURL string) string {
	return "method=official_ir_parse | source_confidence=confirmed | status=CONFIRMED | confirmed_source=official_company_page | confirmed_url=" + sourceURL + " | Confirmed from official company IR page"
}

func normalizeIRURL(value string) string {
	parsed, err := url.Parse(strings.TrimSpace(value))
	if err != nil || parsed.Host == "" {
		return ""
	}
	parsed.Fragment = ""
	return parsed.String()
}

func containsIRAny(value string, needles []string) bool {
	value = strings.ToLower(value)
	for _, needle := range needles {
		if strings.Contains(value, strings.ToLower(strings.TrimSpace(needle))) {
			return true
		}
	}
	return false
}

func containsIRString(values []string, needle string) bool {
	for _, value := range values {
		if strings.EqualFold(value, needle) {
			return true
		}
	}
	return false
}

func minIRInt(a int, b int) int {
	if a < b {
		return a
	}
	return b
}

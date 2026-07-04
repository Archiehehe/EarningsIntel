package marketdata

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

type EarningsDateVerification struct {
	Confirmed bool
	SourceURL string
}

func VerifyOfficialEarningsDate(ctx context.Context, ticker string, companyName string, website string, eventDate string) EarningsDateVerification {
	eventDay, err := time.Parse("2006-01-02", strings.TrimSpace(eventDate))
	if err != nil {
		return EarningsDateVerification{}
	}

	seeds := officialEarningsSeedURLs(website)
	if len(seeds) == 0 {
		return EarningsDateVerification{}
	}

	client := &http.Client{Timeout: 12 * time.Second}
	seen := map[string]bool{}
	queue := make([]string, 0, 32)
	queue = append(queue, seeds...)

	pagesChecked := 0
	for len(queue) > 0 && pagesChecked < 28 {
		pageURL := queue[0]
		queue = queue[1:]
		normalizedURL := normalizeURLForVisit(pageURL)
		if normalizedURL == "" || seen[normalizedURL] {
			continue
		}
		seen[normalizedURL] = true
		pagesChecked++

		body, finalURL, ok := fetchOfficialPage(ctx, client, normalizedURL)
		if !ok {
			continue
		}

		if pageConfirmsEarningsDate(body, ticker, companyName, eventDay) {
			return EarningsDateVerification{Confirmed: true, SourceURL: finalURL}
		}

		if pagesChecked <= len(seeds) {
			for _, link := range extractOfficialCandidateLinks(finalURL, body) {
				if !seen[normalizeURLForVisit(link)] {
					queue = append(queue, link)
				}
			}
		}
	}

	return EarningsDateVerification{}
}

func officialEarningsSeedURLs(website string) []string {
	base, ok := normalizeWebsiteBase(website)
	if !ok {
		return nil
	}

	parsed, err := url.Parse(base)
	if err != nil || parsed.Host == "" {
		return nil
	}

	hosts := []string{parsed.Host}
	rootHost := strings.TrimPrefix(parsed.Host, "www.")
	for _, prefix := range []string{"investors.", "ir."} {
		host := prefix + rootHost
		if !containsString(hosts, host) {
			hosts = append(hosts, host)
		}
	}

	paths := []string{
		"",
		"/investors",
		"/investor-relations",
		"/investors/events",
		"/investor-relations/events",
		"/events",
		"/news",
		"/news-releases",
		"/press-releases",
		"/financial-calendar",
	}

	var urls []string
	for _, host := range hosts {
		for _, path := range paths {
			u := url.URL{Scheme: "https", Host: host, Path: path}
			urls = append(urls, u.String())
		}
	}

	return urls
}

func normalizeWebsiteBase(website string) (string, bool) {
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

func fetchOfficialPage(ctx context.Context, client *http.Client, pageURL string) (string, string, bool) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, pageURL, nil)
	if err != nil {
		return "", "", false
	}
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("User-Agent", "EarningsIntel/1.0")

	resp, err := client.Do(req)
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

func pageConfirmsEarningsDate(body string, ticker string, companyName string, eventDate time.Time) bool {
	text := normalizePageText(body)
	if !containsAny(text, dateVariants(eventDate)) {
		return false
	}

	if !containsAny(text, []string{
		"earnings",
		"financial results",
		"quarterly results",
		"results conference call",
		"earnings call",
		"conference call",
	}) {
		return false
	}

	ticker = strings.ToLower(strings.TrimSpace(ticker))
	if ticker != "" && strings.Contains(text, " "+ticker+" ") {
		return true
	}

	for _, token := range companyIdentityTokens(companyName) {
		if strings.Contains(text, token) {
			return true
		}
	}

	return companyName == ""
}

func extractOfficialCandidateLinks(pageURL string, body string) []string {
	base, err := url.Parse(pageURL)
	if err != nil || base.Host == "" {
		return nil
	}

	linkPattern := regexp.MustCompile(`(?i)href\s*=\s*["']([^"']+)["']`)
	matches := linkPattern.FindAllStringSubmatch(body, 120)

	rootHost := strings.TrimPrefix(strings.ToLower(base.Host), "www.")
	var links []string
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
		if !looksLikeEarningsIRPath(resolved.Path) {
			continue
		}
		resolved.Fragment = ""
		links = append(links, resolved.String())
	}

	return links
}

func looksLikeEarningsIRPath(path string) bool {
	path = strings.ToLower(path)
	return containsAny(path, []string{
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

func normalizePageText(body string) string {
	replacer := strings.NewReplacer(
		"\n", " ",
		"\r", " ",
		"\t", " ",
		"&nbsp;", " ",
		"&#160;", " ",
		"&amp;", "&",
	)
	text := strings.ToLower(replacer.Replace(body))
	tagPattern := regexp.MustCompile(`(?s)<[^>]+>`)
	text = tagPattern.ReplaceAllString(text, " ")
	spacePattern := regexp.MustCompile(`\s+`)
	text = spacePattern.ReplaceAllString(text, " ")
	return " " + strings.TrimSpace(text) + " "
}

func dateVariants(date time.Time) []string {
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

func companyIdentityTokens(companyName string) []string {
	cleaned := strings.ToLower(companyName)
	for _, suffix := range []string{
		", inc.", " inc.", ", inc", " inc", " corporation", " corp.", " corp", " company", " co.", " co",
		" plc", " ltd.", " ltd", " limited", " holdings", " holding", " group",
	} {
		cleaned = strings.ReplaceAll(cleaned, suffix, "")
	}
	fields := strings.Fields(cleaned)
	var tokens []string
	if len(fields) > 0 && len(fields[0]) >= 4 {
		tokens = append(tokens, fields[0])
	}
	if len(fields) > 1 {
		joined := strings.Join(fields[:minInt(2, len(fields))], " ")
		if len(joined) >= 6 {
			tokens = append(tokens, joined)
		}
	}
	return tokens
}

func normalizeURLForVisit(value string) string {
	parsed, err := url.Parse(strings.TrimSpace(value))
	if err != nil || parsed.Host == "" {
		return ""
	}
	parsed.Fragment = ""
	return parsed.String()
}

func containsAny(value string, needles []string) bool {
	for _, needle := range needles {
		if strings.Contains(value, strings.ToLower(strings.TrimSpace(needle))) {
			return true
		}
	}
	return false
}

func containsString(values []string, needle string) bool {
	for _, value := range values {
		if strings.EqualFold(value, needle) {
			return true
		}
	}
	return false
}

func minInt(a int, b int) int {
	if a < b {
		return a
	}
	return b
}

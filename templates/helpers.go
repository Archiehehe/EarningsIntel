package templates

import (
	"net/url"
	"sort"
	"strings"
	"time"

	"insider-earnings-tracker/internal/earnings"
)

func ReactionClass(value string) string {
	value = strings.TrimSpace(value)

	if strings.HasPrefix(value, "+") {
		return "reaction-positive"
	}

	if strings.HasPrefix(value, "-") {
		return "reaction-negative"
	}

	return "reaction-neutral"
}

func EventStatusLabel(event earnings.Event) string {
	if IsEstimatedEvent(event) {
		return "Estimated"
	}

	return "Reported"
}

func EventStatusClass(event earnings.Event) string {
	if IsEstimatedEvent(event) {
		return "event-status estimated-status"
	}

	return "event-status reported-status"
}

func SECCompanyFilingsURL(ticker string) string {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))
	if ticker == "" {
		return "https://www.sec.gov/search-filings"
	}

	return "https://www.sec.gov/cgi-bin/browse-edgar?action=getcompany&CIK=" + url.QueryEscape(ticker) + "&owner=exclude&count=40"
}

func UpcomingEvents(events []earnings.Event) []earnings.Event {
	result := []earnings.Event{}

	for _, event := range events {
		if shouldHideBadFallbackEvent(event) {
			continue
		}

		if IsEstimatedEvent(event) {
			result = append(result, event)
		}
	}

	sort.SliceStable(result, func(i, j int) bool {
		return parseEventDate(result[i].EventDate).Before(parseEventDate(result[j].EventDate))
	})

	return result
}

func ReportedEvents(events []earnings.Event) []earnings.Event {
	result := []earnings.Event{}

	for _, event := range events {
		if shouldHideBadFallbackEvent(event) {
			continue
		}

		if !IsEstimatedEvent(event) {
			result = append(result, event)
		}
	}

	sort.SliceStable(result, func(i, j int) bool {
		return parseEventDate(result[i].EventDate).After(parseEventDate(result[j].EventDate))
	})

	return result
}

func IsEstimatedEvent(event earnings.Event) bool {
	parsed, err := time.Parse("2006-01-02", strings.TrimSpace(event.EventDate))
	if err != nil {
		return false
	}

	today := time.Now().Truncate(24 * time.Hour)
	if parsed.After(today) {
		return true
	}

	actual := strings.ToLower(strings.TrimSpace(event.EPSActual))
	return actual == "" || actual == "n/a" || actual == "pending"
}

func shouldHideBadFallbackEvent(event earnings.Event) bool {
	notes := strings.ToLower(strings.TrimSpace(event.Notes))
	return strings.Contains(notes, "finnhub earnings history")
}

func parseEventDate(value string) time.Time {
	parsed, err := time.Parse("2006-01-02", strings.TrimSpace(value))
	if err != nil {
		return time.Time{}
	}

	return parsed
}

package templates

import (
	"fmt"
	"math"
	"net/url"
	"sort"
	"strconv"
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

func FiscalQuarterLabel(ticker string, value string) string {
	value = strings.TrimSpace(value)
	if value == "" || strings.EqualFold(value, "n/a") {
		return ""
	}

	fields := strings.Fields(value)
	if len(fields) == 2 {
		if strings.HasPrefix(strings.ToUpper(fields[0]), "Q") {
			return strings.ToUpper(fields[0]) + " FY" + fields[1]
		}

		if strings.HasPrefix(strings.ToUpper(fields[1]), "Q") {
			return strings.ToUpper(fields[1]) + " FY" + fields[0]
		}
	}

	periodEnd, err := time.Parse("2006-01-02", value)
	if err != nil {
		return value
	}

	year := periodEnd.Year()

	switch periodEnd.Month() {
	case time.January, time.February:
		return fmt.Sprintf("Q4 FY%d", year)
	case time.March:
		return fmt.Sprintf("Q1 FY%d", year)
	case time.April, time.May:
		return fmt.Sprintf("Q1 FY%d", year+1)
	case time.June:
		return fmt.Sprintf("Q2 FY%d", year)
	case time.July, time.August:
		return fmt.Sprintf("Q2 FY%d", year+1)
	case time.September:
		return fmt.Sprintf("Q3 FY%d", year)
	case time.October, time.November:
		return fmt.Sprintf("Q3 FY%d", year+1)
	case time.December:
		return fmt.Sprintf("Q4 FY%d", year)
	default:
		return value
	}
}

func DisplayValue(value string) string {
	value = strings.TrimSpace(value)
	if value == "" || strings.EqualFold(value, "n/a") {
		return ""
	}

	return value
}

func LatestEPSLabel(events []earnings.Event) string {
	event, ok := latestReportedEventWithEPS(events)
	if !ok {
		return ""
	}

	estimate, errEstimate := parseFloatField(event.EPSEstimate)
	actual, errActual := parseFloatField(event.EPSActual)

	if errEstimate != nil || errActual != nil || estimate == 0 {
		return ""
	}

	surprisePct := ((actual - estimate) / math.Abs(estimate)) * 100

	if math.Abs(surprisePct) < 0.05 {
		return "Inline"
	}

	if surprisePct > 0 {
		return fmt.Sprintf("Beat +%.1f%%", surprisePct)
	}

	return fmt.Sprintf("Miss %.1f%%", surprisePct)
}

func LatestEPSClass(events []earnings.Event) string {
	label := LatestEPSLabel(events)

	if strings.HasPrefix(label, "Beat") {
		return "reaction-positive"
	}

	if strings.HasPrefix(label, "Miss") {
		return "reaction-negative"
	}

	if label != "" {
		return "reaction-neutral"
	}

	return ""
}

func latestReportedEventWithEPS(events []earnings.Event) (earnings.Event, bool) {
	reported := ReportedEvents(events)

	for _, event := range reported {
		if DisplayValue(event.EPSEstimate) == "" || DisplayValue(event.EPSActual) == "" {
			continue
		}

		return event, true
	}

	return earnings.Event{}, false
}

func parseFloatField(value string) (float64, error) {
	value = strings.TrimSpace(value)
	value = strings.ReplaceAll(value, ",", "")

	return strconv.ParseFloat(value, 64)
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

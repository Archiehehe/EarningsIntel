package templates

import (
	"fmt"
	"math"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"insider-earnings-tracker/internal/analyst"
	"insider-earnings-tracker/internal/earnings"
	"insider-earnings-tracker/internal/insiders"
	"insider-earnings-tracker/internal/tickeridentity"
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
		return "n/a"
	}

	fields := strings.Fields(value)
	if len(fields) == 2 {
		first := strings.ToUpper(fields[0])
		second := strings.ToUpper(fields[1])

		if strings.HasPrefix(first, "Q") {
			return first + " FY" + fields[1]
		}

		if strings.HasPrefix(second, "Q") {
			return second + " FY" + fields[0]
		}
	}

	periodEnd, err := time.Parse("2006-01-02", value)
	if err != nil {
		return value
	}

	fyEndMonth := fiscalYearEndMonth(ticker)
	fyStartMonth := time.Month(int(fyEndMonth)%12 + 1)

	offset := (int(periodEnd.Month()) - int(fyStartMonth) + 12) % 12
	quarter := offset/3 + 1

	fiscalYear := periodEnd.Year()
	if periodEnd.Month() > fyEndMonth {
		fiscalYear++
	}

	return fmt.Sprintf("Q%d FY%d", quarter, fiscalYear)
}

func FiscalQuarterLabelForEvent(ticker string, value string, eventDate string) string {
	label := FiscalQuarterLabel(ticker, value)
	if !isMissingValue(label) {
		return label
	}

	reportDate, err := time.Parse("2006-01-02", strings.TrimSpace(eventDate))
	if err != nil {
		return "n/a"
	}

	quarterStartMonth := time.Month(((int(reportDate.Month())-1)/3)*3 + 1)
	periodEnd := time.Date(reportDate.Year(), quarterStartMonth, 1, 0, 0, 0, 0, reportDate.Location()).AddDate(0, 0, -1)

	return FiscalQuarterLabel(ticker, periodEnd.Format("2006-01-02"))
}
func fiscalYearEndMonth(ticker string) time.Month {
	switch strings.ToUpper(strings.TrimSpace(ticker)) {
	case "BABA":
		return time.March
	case "AAPL":
		return time.September
	case "NVDA", "CRWD", "SNOW":
		return time.January
	default:
		return time.December
	}
}

func DisplayValue(value string) string {
	value = strings.TrimSpace(value)
	if isMissingValue(value) {
		return "n/a"
	}

	return value
}

func DisplayEPSValue(value string, notes string, field string) string {
	value = strings.TrimSpace(value)
	if isMissingValue(value) {
		return "n/a"
	}

	if isZeroValue(value) && !epsFieldReported(notes, field) {
		return "n/a"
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
		if !validEstimateForSurprise(event) || !validActualForSurprise(event) {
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

func isMissingValue(value string) bool {
	value = strings.TrimSpace(value)
	return value == "" ||
		strings.EqualFold(value, "n/a") ||
		strings.EqualFold(value, "pending") ||
		strings.EqualFold(value, "null") ||
		strings.EqualFold(value, "none")
}

func validEstimateForSurprise(event earnings.Event) bool {
	if isMissingValue(event.EPSEstimate) {
		return false
	}

	estimate, err := parseFloatField(event.EPSEstimate)
	if err != nil || estimate == 0 {
		return false
	}

	if isZeroValue(event.EPSEstimate) && !epsFieldReported(event.Notes, "estimate") {
		return false
	}

	return true
}

func validActualForSurprise(event earnings.Event) bool {
	if isMissingValue(event.EPSActual) {
		return false
	}

	if isZeroValue(event.EPSActual) && !epsFieldReported(event.Notes, "actual") {
		return false
	}

	return true
}

func isZeroValue(value string) bool {
	parsed, err := parseFloatField(value)
	return err == nil && parsed == 0
}

func epsFieldReported(notes string, field string) bool {
	notes = strings.ToLower(strings.TrimSpace(notes))
	field = strings.ToLower(strings.TrimSpace(field))
	return strings.Contains(notes, "eps "+field+" reported")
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
			if allReactionsNA(event) {
				continue
			}
			result = append(result, event)
		}
	}

	sort.SliceStable(result, func(i, j int) bool {
		return parseEventDate(result[i].EventDate).After(parseEventDate(result[j].EventDate))
	})

	return result
}

func allReactionsNA(event earnings.Event) bool {
	return isMissingValue(event.Reaction1DPct) &&
		isMissingValue(event.Reaction3DPct) &&
		isMissingValue(event.Reaction1WPct)
}

func IsEstimatedEvent(event earnings.Event) bool {
	parsed, err := time.Parse("2006-01-02", strings.TrimSpace(event.EventDate))
	if err != nil {
		return false
	}

	today := time.Now().Truncate(24 * time.Hour)
	return parsed.After(today)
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
func InsiderSummaryLabel(transactions []insiders.Transaction) string {
	buys := 0
	sells := 0

	for _, transaction := range transactions {
		label := strings.ToLower(strings.TrimSpace(transaction.TransactionLabel))
		code := strings.ToLower(strings.TrimSpace(transaction.TransactionCode))

		if strings.Contains(label, "purchase") || strings.Contains(code, "buy") {
			buys++
			continue
		}

		if strings.Contains(label, "sale") || strings.Contains(code, "sell") {
			sells++
		}
	}

	return fmt.Sprintf("%d buys / %d sells", buys, sells)
}

func InsiderCardLabel(transactions []insiders.Transaction, profile tickeridentity.Profile) string {
	return InsiderSummaryLabel(transactions)
}

func NasdaqInsiderActivityURL(ticker string) string {
	ticker = strings.ToLower(strings.TrimSpace(ticker))
	if ticker == "" {
		return "https://www.nasdaq.com/market-activity/stocks/insider-activity"
	}

	return "https://www.nasdaq.com/market-activity/stocks/" + url.PathEscape(ticker) + "/insider-activity"
}

func IsLimitedForeignCoverage(transactions []insiders.Transaction, profile tickeridentity.Profile) bool {
	return len(transactions) == 0 && (profile.IsADR || profile.IsForeignIssuer)
}

func FormatPriceTarget(value float64) string {
	if value <= 0 {
		return "n/a"
	}

	return fmt.Sprintf("$%.2f", value)
}

func AnalystTargetSubtext(target analyst.PriceTarget) string {
	if target.UpsidePercent > 0 {
		return fmt.Sprintf("+%.1f%% upside", target.UpsidePercent)
	}

	if target.UpsidePercent < 0 {
		return fmt.Sprintf("%.1f%% downside", target.UpsidePercent)
	}

	return "upside n/a"
}

func AnalystTargetSubtextClass(target analyst.PriceTarget) string {
	if target.UpsidePercent > 0 {
		return "reaction-positive"
	}

	if target.UpsidePercent < 0 {
		return "reaction-negative"
	}

	return "reaction-neutral"
}

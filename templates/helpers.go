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
		return earnings.UpcomingStatusLabel(event.Notes)
	}

	return "Reported"
}

func EventStatusClass(event earnings.Event) string {
	if IsEstimatedEvent(event) {
		return UpcomingStatusClass(event.Notes)
	}

	return "event-status reported-status"
}

func PortfolioEventStatusLabel(event earnings.PortfolioEvent) string {
	return earnings.UpcomingStatusLabel(event.Notes)
}

func PortfolioEventStatusClass(event earnings.PortfolioEvent) string {
	return UpcomingStatusClass(event.Notes)
}

func NextNDaysEventsSummary(events []earnings.PortfolioEvent, days int) string {
	count := countEventsWithinDays(events, days, "")
	return fmt.Sprintf("%d earnings", count)
}

func countEventsWithinDays(events []earnings.PortfolioEvent, days int, status string) int {
	if days <= 0 {
		return 0
	}

	today := time.Now().Truncate(24 * time.Hour)
	end := today.AddDate(0, 0, days)
	count := 0

	for _, event := range events {
		eventDate, err := time.Parse("2006-01-02", strings.TrimSpace(event.EventDate))
		if err != nil {
			continue
		}
		eventDate = eventDate.Truncate(24 * time.Hour)
		if eventDate.Before(today) || eventDate.After(end) {
			continue
		}
		if status != "" && !strings.EqualFold(PortfolioEventStatusLabel(event), status) {
			continue
		}
		count++
	}

	return count
}

func UpcomingStatusClass(notes string) string {
	switch earnings.UpcomingStatusLabel(notes) {
	case "CONFIRMED":
		return "event-status confirmed-status"
	case "PROJECTED":
		return "event-status projected-status"
	case "ESTIMATED":
		return "event-status estimated-status"
	default:
		return "event-status unknown-status"
	}
}

func SECCompanyFilingsURL(ticker string) string {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))
	if ticker == "" {
		return "https://www.sec.gov/search-filings"
	}

	return "https://www.sec.gov/cgi-bin/browse-edgar?action=getcompany&CIK=" + url.QueryEscape(ticker) + "&owner=exclude&count=40"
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

	if earnings.IsSuspiciousEPSValue(value, notes) {
		return "n/a"
	}

	return value
}

func EPSBasisSuffix(notes string) string {
	basis := earnings.ExtractEPSBasis(notes)
	if basis == "" || basis == "unknown" {
		return ""
	}
	return " (" + basis + ")"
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

		if IsEstimatedEvent(event) && earnings.IsDisplayableUpcomingNotes(event.Notes) {
			result = append(result, event)
		}
	}

	sort.SliceStable(result, func(i, j int) bool {
		return parseEventDate(result[i].EventDate).Before(parseEventDate(result[j].EventDate))
	})

	if len(result) > 1 {
		return result[:1]
	}

	return result
}

func ReportedEvents(events []earnings.Event) []earnings.Event {
	result := []earnings.Event{}

	for _, event := range events {
		if shouldHideBadFallbackEvent(event) {
			continue
		}

		if !IsEstimatedEvent(event) {
			if allReactionsNA(event) && !hasUsefulEPS(event) {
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

func hasUsefulEPS(event earnings.Event) bool {
	if !isMissingValue(event.EPSEstimate) && !isZeroValue(event.EPSEstimate) {
		return true
	}
	if !isMissingValue(event.EPSActual) && !isZeroValue(event.EPSActual) {
		return true
	}
	return false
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
	return InsiderTickerSummaryFor("", "", transactions).SignalLabel
}

func InsiderCardLabel(transactions []insiders.Transaction, profile tickeridentity.Profile) string {
	summary := InsiderTickerSummaryFor("", profile.CompanyName, transactions)

	if summary.TransactionCount == 0 {
		if profile.IsADR || profile.IsForeignIssuer {
			return "Coverage limited"
		}
		return "No insider data"
	}

	switch summary.SignalLabel {
	case "Bullish accumulation":
		return fmt.Sprintf("Bullish: %d open-market buy(s)", summary.OpenMarketBuys)
	case "Bearish distribution":
		return fmt.Sprintf("Bearish: %d open-market sell(s)", summary.OpenMarketSells)
	case "Automatic / neutral":
		return fmt.Sprintf("Routine: %d routine row(s)", summary.AutomaticSales+summary.Grants+summary.OptionExercises+summary.NonOpenMarket)
	default:
		return fmt.Sprintf("Mixed: %d buys / %d sells", summary.OpenMarketBuys, summary.OpenMarketSells)
	}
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

type InsiderTransactionClassification struct {
	Label        string
	Tone         string
	Class        string
	IsOpenMarket bool
}

type InsiderTickerSummary struct {
	Ticker                string
	CompanyName           string
	TransactionCount      int
	OpenMarketBuys        int
	OpenMarketBuyShares   int64
	OpenMarketSells       int
	OpenMarketSellShares  int64
	AutomaticSales        int
	AutomaticSaleShares   int64
	Grants                int
	OptionExercises       int
	NonOpenMarket         int
	NonOpenMarketShares   int64
	NetOpenMarketShares   int64
	NetOpenMarketValue    float64
	LatestFilingDate      string
	LatestTransactionDate string
	LatestTransaction     string
	SignalLabel           string
	SignalClass           string
	SignalDetail          string
}

type InsiderPortfolioSummary struct {
	TrackedTickers       int
	Bullish              int
	Bearish              int
	Neutral              int
	Automatic            int
	OpenMarketBuys       int
	OpenMarketBuyShares  int64
	OpenMarketSells      int
	OpenMarketSellShares int64
	LatestFilingDate     string
}

type InsiderPageData struct {
	Notice               string
	SelectedTicker       string
	SelectedCompanyName  string
	SelectedSummary      InsiderTickerSummary
	SelectedTransactions []insiders.Transaction
	HasSelected          bool
	PortfolioSummary     InsiderPortfolioSummary
	WatchlistSummaries   []InsiderTickerSummary
}

func InsiderTransactionClassificationFor(transaction insiders.Transaction) InsiderTransactionClassification {
	label := strings.ToLower(strings.TrimSpace(transaction.TransactionLabel))
	code := strings.ToLower(strings.TrimSpace(transaction.TransactionCode))
	name := strings.ToLower(strings.TrimSpace(transaction.Name))

	containsAny := func(value string, keywords ...string) bool {
		for _, keyword := range keywords {
			if strings.Contains(value, keyword) {
				return true
			}
		}
		return false
	}

	switch {
	case containsAny(label, "purchase", "buy", "acquisition") || code == "p" || code == "buy":
		return InsiderTransactionClassification{Label: "Open-market buy", Tone: "bullish", Class: "insider-signal-bullish", IsOpenMarket: true}
	case containsAny(label, "automatic sale", "automatic disposition", "10b5-1", "planned sale") || containsAny(name, "10b5-1", "automatic"):
		return InsiderTransactionClassification{Label: "Automatic sale", Tone: "automatic", Class: "insider-signal-automatic"}
	case containsAny(label, "sale", "sell") || code == "s" || code == "sell":
		if containsAny(label, "disposition", "non-open") || containsAny(name, "non-open", "disposition") {
			return InsiderTransactionClassification{Label: "Non-open-market disposition", Tone: "neutral", Class: "insider-signal-neutral"}
		}
		return InsiderTransactionClassification{Label: "Open-market sell", Tone: "bearish", Class: "insider-signal-bearish", IsOpenMarket: true}
	case containsAny(label, "grant", "award") || code == "g" || code == "a":
		return InsiderTransactionClassification{Label: "Grant / award", Tone: "neutral", Class: "insider-signal-neutral"}
	case containsAny(label, "option exercise", "exercise") || code == "m" || code == "x":
		return InsiderTransactionClassification{Label: "Option exercise", Tone: "neutral", Class: "insider-signal-neutral"}
	case containsAny(label, "disposition") || code == "d" || code == "j":
		return InsiderTransactionClassification{Label: "Non-open-market disposition", Tone: "neutral", Class: "insider-signal-neutral"}
	default:
		return InsiderTransactionClassification{Label: "Other / non-open-market", Tone: "neutral", Class: "insider-signal-neutral"}
	}
}

func InsiderTickerSummaryFor(ticker string, companyName string, transactions []insiders.Transaction) InsiderTickerSummary {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))
	companyName = strings.TrimSpace(companyName)

	summary := InsiderTickerSummary{
		Ticker:      ticker,
		CompanyName: companyName,
	}

	var latestFiling time.Time
	var latestTransaction time.Time

	for _, transaction := range transactions {
		summary.TransactionCount++
		classification := InsiderTransactionClassificationFor(transaction)
		shares := transaction.Shares
		value := transaction.Value

		if classification.IsOpenMarket {
			if strings.Contains(strings.ToLower(classification.Label), "buy") {
				summary.OpenMarketBuys++
				summary.OpenMarketBuyShares += shares
				summary.NetOpenMarketShares += shares
				summary.NetOpenMarketValue += value
			} else {
				summary.OpenMarketSells++
				summary.OpenMarketSellShares += shares
				summary.NetOpenMarketShares -= shares
				summary.NetOpenMarketValue -= value
			}
		}

		switch classification.Label {
		case "Automatic sale":
			summary.AutomaticSales++
			summary.AutomaticSaleShares += shares
		case "Grant / award":
			summary.Grants++
		case "Option exercise":
			summary.OptionExercises++
		case "Non-open-market disposition":
			summary.NonOpenMarket++
			summary.NonOpenMarketShares += shares
		case "Other / non-open-market":
			summary.NonOpenMarket++
			summary.NonOpenMarketShares += shares
		}

		if parsed, err := time.Parse("2006-01-02", strings.TrimSpace(transaction.FilingDate)); err == nil && parsed.After(latestFiling) {
			latestFiling = parsed
			summary.LatestFilingDate = parsed.Format("Jan 2, 2006")
		}
		if parsed, err := time.Parse("2006-01-02", strings.TrimSpace(transaction.TransactionDate)); err == nil && parsed.After(latestTransaction) {
			latestTransaction = parsed
			summary.LatestTransactionDate = parsed.Format("Jan 2, 2006")
			summary.LatestTransaction = classification.Label
		}
	}

	switch {
	case summary.TransactionCount == 0:
		summary.SignalLabel = "No insider data"
		summary.SignalClass = "insider-signal-unavailable"
		summary.SignalDetail = "No cached insider transactions are available yet."
	case summary.OpenMarketBuys > summary.OpenMarketSells && summary.NetOpenMarketShares > 0:
		summary.SignalLabel = "Bullish accumulation"
		summary.SignalClass = "insider-signal-bullish"
		summary.SignalDetail = fmt.Sprintf("%d open-market buy(s) versus %d sell(s).", summary.OpenMarketBuys, summary.OpenMarketSells)
	case summary.OpenMarketSells > summary.OpenMarketBuys && summary.NetOpenMarketShares < 0:
		summary.SignalLabel = "Bearish distribution"
		summary.SignalClass = "insider-signal-bearish"
		summary.SignalDetail = fmt.Sprintf("%d open-market sell(s) versus %d buy(s).", summary.OpenMarketSells, summary.OpenMarketBuys)
	case summary.AutomaticSales > 0 && summary.OpenMarketBuys == 0 && summary.OpenMarketSells == 0:
		summary.SignalLabel = "Automatic / neutral"
		summary.SignalClass = "insider-signal-automatic"
		summary.SignalDetail = fmt.Sprintf("%d automatic or routine transaction(s).", summary.AutomaticSales)
	default:
		summary.SignalLabel = "Mixed / neutral"
		summary.SignalClass = "insider-signal-neutral"
		summary.SignalDetail = fmt.Sprintf("%d open-market buy(s), %d open-market sell(s), and %d routine transaction(s).", summary.OpenMarketBuys, summary.OpenMarketSells, summary.AutomaticSales+summary.Grants+summary.OptionExercises+summary.NonOpenMarket)
	}

	return summary
}

func InsiderTransactionSignalClass(transaction insiders.Transaction) string {
	return InsiderTransactionClassificationFor(transaction).Class
}

func InsiderTransactionSignalLabel(transaction insiders.Transaction) string {
	return InsiderTransactionClassificationFor(transaction).Label
}

func InsiderTransactionSignalTone(transaction insiders.Transaction) string {
	return InsiderTransactionClassificationFor(transaction).Tone
}

func InsiderCurrency(value float64) string {
	if value == 0 {
		return "n/a"
	}
	negative := value < 0
	if negative {
		value = math.Abs(value)
	}
	formatted := fmt.Sprintf("$%.0f", value)
	if negative {
		return "-" + formatted
	}
	return formatted
}

func InsiderShares(value int64) string {
	if value == 0 {
		return "n/a"
	}
	return fmt.Sprintf("%s shares", formatIntegerWithCommas(value))
}

func BuildInsiderPortfolioSummary(summaries []InsiderTickerSummary) InsiderPortfolioSummary {
	portfolio := InsiderPortfolioSummary{
		TrackedTickers: len(summaries),
	}

	for _, summary := range summaries {
		portfolio.OpenMarketBuys += summary.OpenMarketBuys
		portfolio.OpenMarketBuyShares += summary.OpenMarketBuyShares
		portfolio.OpenMarketSells += summary.OpenMarketSells
		portfolio.OpenMarketSellShares += summary.OpenMarketSellShares

		switch summary.SignalClass {
		case "insider-signal-bullish":
			portfolio.Bullish++
		case "insider-signal-bearish":
			portfolio.Bearish++
		case "insider-signal-automatic":
			portfolio.Automatic++
		default:
			portfolio.Neutral++
		}

		if summary.LatestFilingDate != "" {
			if portfolio.LatestFilingDate == "" {
				portfolio.LatestFilingDate = summary.LatestFilingDate
				continue
			}

			current, errCurrent := time.Parse("Jan 2, 2006", portfolio.LatestFilingDate)
			candidate, errCandidate := time.Parse("Jan 2, 2006", summary.LatestFilingDate)
			if errCurrent != nil && errCandidate == nil {
				portfolio.LatestFilingDate = summary.LatestFilingDate
				continue
			}
			if errCurrent == nil && errCandidate == nil && candidate.After(current) {
				portfolio.LatestFilingDate = summary.LatestFilingDate
			}
		}
	}

	return portfolio
}

func formatIntegerWithCommas(value int64) string {
	negative := value < 0
	if negative {
		value = -value
	}
	digits := fmt.Sprintf("%d", value)
	if len(digits) <= 3 {
		if negative {
			return "-" + digits
		}
		return digits
	}

	parts := []string{}
	for len(digits) > 3 {
		parts = append([]string{digits[len(digits)-3:]}, parts...)
		digits = digits[:len(digits)-3]
	}
	parts = append([]string{digits}, parts...)

	result := strings.Join(parts, ",")
	if negative {
		return "-" + result
	}
	return result
}

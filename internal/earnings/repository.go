package earnings

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Event struct {
	ID            int64
	Ticker        string
	EventDate     string
	Quarter       string
	EPSEstimate   string
	EPSActual     string
	ReactionPct   string
	Reaction1DPct string
	Reaction3DPct string
	Reaction1WPct string
	Notes         string
	CreatedAt     string
}

type PortfolioEvent struct {
	Ticker        string
	CompanyName   string
	EventDate     string
	Quarter       string
	EPSEstimate   string
	EPSActual     string
	Reaction1DPct string
	Reaction3DPct string
	Reaction1WPct string
	Notes         string
}

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) ListByTicker(ctx context.Context, ticker string) ([]Event, error) {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))

	rows, err := r.db.QueryContext(ctx, `
SELECT
id,
ticker,
event_date,
COALESCE(quarter, ''),
COALESCE(eps_estimate, ''),
COALESCE(eps_actual, ''),
COALESCE(reaction_pct, ''),
COALESCE(reaction_1d_pct, 'n/a'),
COALESCE(reaction_3d_pct, 'n/a'),
COALESCE(reaction_1w_pct, 'n/a'),
COALESCE(notes, ''),
created_at
FROM earnings_events
WHERE ticker = ?
ORDER BY event_date DESC
`, ticker)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var events []Event

	for rows.Next() {
		var event Event

		if err := rows.Scan(
			&event.ID,
			&event.Ticker,
			&event.EventDate,
			&event.Quarter,
			&event.EPSEstimate,
			&event.EPSActual,
			&event.ReactionPct,
			&event.Reaction1DPct,
			&event.Reaction3DPct,
			&event.Reaction1WPct,
			&event.Notes,
			&event.CreatedAt,
		); err != nil {
			return nil, err
		}

		events = append(events, event)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	events = normalizeEvents(events)
	events = DeduplicateUpcomingEvents(events)

	return events, nil
}

func (r *Repository) ListPortfolioEventsAsc(ctx context.Context, startDate string, endDate string) ([]PortfolioEvent, error) {
	return r.listPortfolioEvents(ctx, startDate, endDate, "ASC")
}

func (r *Repository) ListPortfolioEventsDesc(ctx context.Context, startDate string, endDate string) ([]PortfolioEvent, error) {
	return r.listPortfolioEvents(ctx, startDate, endDate, "DESC")
}

func (r *Repository) ListPortfolioEvents(ctx context.Context, startDate string, endDate string) ([]PortfolioEvent, error) {
	return r.ListPortfolioEventsAsc(ctx, startDate, endDate)
}

func (r *Repository) listPortfolioEvents(ctx context.Context, startDate string, endDate string, direction string) ([]PortfolioEvent, error) {
	orderDirection := "ASC"
	if strings.ToUpper(strings.TrimSpace(direction)) == "DESC" {
		orderDirection = "DESC"
	}

	query := `
SELECT
e.ticker,
COALESCE(w.company_name, e.ticker),
e.event_date,
COALESCE(e.quarter, ''),
COALESCE(e.eps_estimate, ''),
COALESCE(e.eps_actual, ''),
COALESCE(e.reaction_1d_pct, 'n/a'),
COALESCE(e.reaction_3d_pct, 'n/a'),
COALESCE(e.reaction_1w_pct, 'n/a'),
COALESCE(e.notes, '')
FROM earnings_events e
LEFT JOIN watchlist w ON w.ticker = e.ticker
WHERE e.event_date >= ?
  AND e.event_date <= ?
ORDER BY e.event_date ` + orderDirection + `, e.ticker ASC
`

	rows, err := r.db.QueryContext(ctx, query, startDate, endDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var events []PortfolioEvent

	for rows.Next() {
		var event PortfolioEvent

		if err := rows.Scan(
			&event.Ticker,
			&event.CompanyName,
			&event.EventDate,
			&event.Quarter,
			&event.EPSEstimate,
			&event.EPSActual,
			&event.Reaction1DPct,
			&event.Reaction3DPct,
			&event.Reaction1WPct,
			&event.Notes,
		); err != nil {
			return nil, err
		}

		events = append(events, event)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	events = normalizePortfolioEvents(events)
	events = DeduplicateUpcomingPortfolioEvents(events)

	return events, nil
}

func (r *Repository) Create(ctx context.Context, event Event) error {
	event.Ticker = strings.ToUpper(strings.TrimSpace(event.Ticker))
	event = normalizeEvent(event)

	_, err := r.db.ExecContext(ctx, `
INSERT INTO earnings_events (
ticker,
event_date,
quarter,
eps_estimate,
eps_actual,
reaction_pct,
reaction_1d_pct,
reaction_3d_pct,
reaction_1w_pct,
notes
)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
`,
		event.Ticker,
		event.EventDate,
		event.Quarter,
		event.EPSEstimate,
		event.EPSActual,
		event.ReactionPct,
		event.Reaction1DPct,
		event.Reaction3DPct,
		event.Reaction1WPct,
		event.Notes,
	)

	return err
}

func (r *Repository) ReplaceForTicker(ctx context.Context, ticker string, events []Event) error {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))
	events = normalizeEvents(events)
	events = DeduplicateUpcomingEvents(events)

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM earnings_events WHERE ticker = ?`, ticker); err != nil {
		tx.Rollback()
		return err
	}

	for _, event := range events {
		event.Ticker = ticker

		_, err := tx.ExecContext(ctx, `
INSERT INTO earnings_events (
ticker,
event_date,
quarter,
eps_estimate,
eps_actual,
reaction_pct,
reaction_1d_pct,
reaction_3d_pct,
reaction_1w_pct,
notes
)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
`,
			event.Ticker,
			event.EventDate,
			event.Quarter,
			event.EPSEstimate,
			event.EPSActual,
			event.ReactionPct,
			event.Reaction1DPct,
			event.Reaction3DPct,
			event.Reaction1WPct,
			event.Notes,
		)
		if err != nil {
			tx.Rollback()
			return err
		}
	}

	return tx.Commit()
}

func normalizeEvents(events []Event) []Event {
	normalized := make([]Event, 0, len(events))
	for _, event := range events {
		normalized = append(normalized, normalizeEvent(event))
	}

	return normalized
}

func normalizeEvent(event Event) Event {
	event.Ticker = strings.ToUpper(strings.TrimSpace(event.Ticker))
	event.EventDate = strings.TrimSpace(event.EventDate)
	event.Quarter = strings.TrimSpace(event.Quarter)
	event.EPSEstimate = normalizeEPSField(event.EPSEstimate)
	event.EPSActual = normalizeEPSField(event.EPSActual)
	event.ReactionPct = normalizeReactionField(event.ReactionPct)
	event.Reaction1DPct = normalizeReactionField(event.Reaction1DPct)
	event.Reaction3DPct = normalizeReactionField(event.Reaction3DPct)
	event.Reaction1WPct = normalizeReactionField(event.Reaction1WPct)
	event.Notes = strings.TrimSpace(event.Notes)

	return event
}

func normalizePortfolioEvents(events []PortfolioEvent) []PortfolioEvent {
	normalized := make([]PortfolioEvent, 0, len(events))
	for _, event := range events {
		normalized = append(normalized, normalizePortfolioEvent(event))
	}

	return normalized
}

func normalizePortfolioEvent(event PortfolioEvent) PortfolioEvent {
	event.Ticker = strings.ToUpper(strings.TrimSpace(event.Ticker))
	event.CompanyName = strings.TrimSpace(event.CompanyName)
	event.EventDate = strings.TrimSpace(event.EventDate)
	event.Quarter = strings.TrimSpace(event.Quarter)
	event.EPSEstimate = normalizeEPSField(event.EPSEstimate)
	event.EPSActual = normalizeEPSField(event.EPSActual)
	event.Reaction1DPct = normalizeReactionField(event.Reaction1DPct)
	event.Reaction3DPct = normalizeReactionField(event.Reaction3DPct)
	event.Reaction1WPct = normalizeReactionField(event.Reaction1WPct)
	event.Notes = strings.TrimSpace(event.Notes)

	return event
}

func normalizeEPSField(value string) string {
	value = strings.TrimSpace(value)
	if value == "" || strings.EqualFold(value, "null") || strings.EqualFold(value, "none") || strings.EqualFold(value, "pending") {
		return "n/a"
	}

	return value
}

func normalizeReactionField(value string) string {
	value = strings.TrimSpace(value)
	if value == "" || strings.EqualFold(value, "null") || strings.EqualFold(value, "none") || strings.EqualFold(value, "pending") {
		return "n/a"
	}

	return value
}

func DeduplicateUpcomingEvents(events []Event) []Event {
	reported := make([]Event, 0, len(events))
	upcoming := make([]Event, 0, len(events))

	for _, event := range events {
		if isFutureEventDate(event.EventDate) {
			upcoming = append(upcoming, event)
			continue
		}
		reported = append(reported, event)
	}

	dedupedUpcoming := deduplicateUpcoming(upcoming, eventAdapter{})
	if len(dedupedUpcoming) < len(upcoming) {
		logDedupedEvents("upcoming earnings", upcoming, dedupedUpcoming)
	}

	dedupedReported := deduplicateReported(reported)
	if len(dedupedReported) < len(reported) {
		logDedupedEvents("reported earnings", reported, dedupedReported)
	}

	sortReportedEventsDesc(dedupedReported)
	sortUpcomingEventsAsc(dedupedUpcoming)

	return append(dedupedUpcoming, dedupedReported...)
}

func DeduplicateUpcomingPortfolioEvents(events []PortfolioEvent) []PortfolioEvent {
	reported := make([]PortfolioEvent, 0, len(events))
	upcoming := make([]PortfolioEvent, 0, len(events))

	for _, event := range events {
		if isFutureEventDate(event.EventDate) {
			upcoming = append(upcoming, event)
			continue
		}
		reported = append(reported, event)
	}

	dedupedUpcoming := deduplicateUpcoming(upcoming, portfolioEventAdapter{})
	if len(dedupedUpcoming) < len(upcoming) {
		logDedupedPortfolioEvents(upcoming, dedupedUpcoming)
	}

	dedupedReported := deduplicateReportedPortfolio(reported)
	if len(dedupedReported) < len(reported) {
		logDedupedPortfolioEvents(reported, dedupedReported)
	}

	sortReportedPortfolioEventsDesc(dedupedReported)
	sortUpcomingPortfolioEventsAsc(dedupedUpcoming)

	return append(dedupedUpcoming, dedupedReported...)
}

type upcomingAdapter[T any] interface {
	ticker(T) string
	eventDate(T) string
	quarter(T) string
	epsEstimate(T) string
	notes(T) string
	createdAt(T) string
}

type upcomingGroup[T any] struct {
	best      T
	hasBest   bool
	startDate time.Time
	quarter   string
	members   []T
}

type eventAdapter struct{}

func (eventAdapter) ticker(event Event) string      { return event.Ticker }
func (eventAdapter) eventDate(event Event) string   { return event.EventDate }
func (eventAdapter) quarter(event Event) string     { return event.Quarter }
func (eventAdapter) epsEstimate(event Event) string { return event.EPSEstimate }
func (eventAdapter) notes(event Event) string       { return event.Notes }
func (eventAdapter) createdAt(event Event) string   { return event.CreatedAt }

type portfolioEventAdapter struct{}

func (portfolioEventAdapter) ticker(event PortfolioEvent) string      { return event.Ticker }
func (portfolioEventAdapter) eventDate(event PortfolioEvent) string   { return event.EventDate }
func (portfolioEventAdapter) quarter(event PortfolioEvent) string     { return event.Quarter }
func (portfolioEventAdapter) epsEstimate(event PortfolioEvent) string { return event.EPSEstimate }
func (portfolioEventAdapter) notes(event PortfolioEvent) string       { return event.Notes }
func (portfolioEventAdapter) createdAt(event PortfolioEvent) string   { return "" }

func deduplicateUpcoming[T any](events []T, adapter upcomingAdapter[T]) []T {
	sort.SliceStable(events, func(i, j int) bool {
		tickerI := strings.ToUpper(strings.TrimSpace(adapter.ticker(events[i])))
		tickerJ := strings.ToUpper(strings.TrimSpace(adapter.ticker(events[j])))
		if tickerI != tickerJ {
			return tickerI < tickerJ
		}

		return parseDate(adapter.eventDate(events[i])).Before(parseDate(adapter.eventDate(events[j])))
	})

	groups := []upcomingGroup[T]{}
	for _, event := range events {
		eventDate := parseDate(adapter.eventDate(event))
		if eventDate.IsZero() {
			continue
		}

		groupIndex := findUpcomingGroup(groups, event, eventDate, adapter)
		if groupIndex == -1 {
			groups = append(groups, upcomingGroup[T]{
				best:      event,
				hasBest:   true,
				startDate: eventDate,
				quarter:   canonicalQuarter(adapter.quarter(event)),
				members:   []T{event},
			})
			continue
		}

		groups[groupIndex].members = append(groups[groupIndex].members, event)
		if shouldReplaceUpcoming(groups[groupIndex].best, event, adapter) {
			groups[groupIndex].best = event
		}
	}

	result := make([]T, 0, len(groups))
	for _, group := range groups {
		if group.hasBest {
			mergeUpcomingMetadata(&group.best, group.members, adapter)
			result = append(result, group.best)
		}
	}

	return result
}

func findUpcomingGroup[T any](groups []upcomingGroup[T], event T, eventDate time.Time, adapter upcomingAdapter[T]) int {
	eventTicker := strings.ToUpper(strings.TrimSpace(adapter.ticker(event)))
	eventQuarter := canonicalQuarter(adapter.quarter(event))

	for i, group := range groups {
		groupTicker := strings.ToUpper(strings.TrimSpace(adapter.ticker(group.best)))
		if groupTicker != eventTicker {
			continue
		}

		if eventQuarter != "" && group.quarter != "" && eventQuarter == group.quarter {
			return i
		}

		if eventQuarter == "" || group.quarter == "" {
			if absDuration(eventDate.Sub(group.startDate)) <= 14*24*time.Hour {
				return i
			}
		}
	}

	return -1
}

func shouldReplaceUpcoming[T any](current T, candidate T, adapter upcomingAdapter[T]) bool {
	currentConfirmed := isConfirmedUpcoming(adapter.notes(current))
	candidateConfirmed := isConfirmedUpcoming(adapter.notes(candidate))
	if currentConfirmed != candidateConfirmed {
		return candidateConfirmed
	}

	currentQuarter := canonicalQuarter(adapter.quarter(current)) != ""
	candidateQuarter := canonicalQuarter(adapter.quarter(candidate)) != ""
	if currentQuarter != candidateQuarter {
		return candidateQuarter
	}

	currentEstimate := hasEPSValue(adapter.epsEstimate(current))
	candidateEstimate := hasEPSValue(adapter.epsEstimate(candidate))
	if currentEstimate != candidateEstimate {
		return candidateEstimate
	}

	currentProvider := providerPriority(adapter.notes(current))
	candidateProvider := providerPriority(adapter.notes(candidate))
	if currentProvider != candidateProvider {
		return candidateProvider > currentProvider
	}

	currentCreated := parseTimestamp(adapter.createdAt(current))
	candidateCreated := parseTimestamp(adapter.createdAt(candidate))
	if !currentCreated.Equal(candidateCreated) {
		return candidateCreated.After(currentCreated)
	}

	return parseDate(adapter.eventDate(candidate)).Before(parseDate(adapter.eventDate(current)))
}

func mergeUpcomingMetadata[T any](best *T, members []T, adapter upcomingAdapter[T]) {
	for _, member := range members {
		if canonicalQuarter(adapter.quarter(*best)) == "" {
			if quarter := canonicalQuarter(adapter.quarter(member)); quarter != "" {
				setUpcomingQuarter(best, adapter.quarter(member), adapter)
			}
		}

		if !hasEPSValue(adapter.epsEstimate(*best)) && hasEPSValue(adapter.epsEstimate(member)) {
			setUpcomingEPSEstimate(best, adapter.epsEstimate(member), adapter)
		}
	}
}

func deduplicateReported(events []Event) []Event {
	if len(events) <= 1 {
		return events
	}

	groups := map[string][]Event{}
	groupOrder := []string{}

	for _, event := range events {
		key := reportedGroupKey(event)
		if _, ok := groups[key]; !ok {
			groupOrder = append(groupOrder, key)
		}
		groups[key] = append(groups[key], event)
	}

	result := make([]Event, 0, len(groups))
	for _, key := range groupOrder {
		group := groups[key]
		if len(group) == 1 {
			result = append(result, group[0])
		} else {
			result = append(result, selectBestReportedEvent(group))
		}
	}

	return result
}

func deduplicateReportedPortfolio(events []PortfolioEvent) []PortfolioEvent {
	if len(events) <= 1 {
		return events
	}

	groups := map[string][]PortfolioEvent{}
	groupOrder := []string{}

	for _, event := range events {
		key := reportedGroupKeyPortfolio(event)
		if _, ok := groups[key]; !ok {
			groupOrder = append(groupOrder, key)
		}
		groups[key] = append(groups[key], event)
	}

	result := make([]PortfolioEvent, 0, len(groups))
	for _, key := range groupOrder {
		group := groups[key]
		if len(group) == 1 {
			result = append(result, group[0])
		} else {
			result = append(result, selectBestReportedPortfolioEvent(group))
		}
	}

	return result
}

func reportedGroupKey(event Event) string {
	ticker := strings.ToUpper(event.Ticker)

	year, qtr, ok := extractFiscalQuarter(event.Ticker, event.Quarter, event.EventDate)
	if ok {
		return fmt.Sprintf("%s|FQ%dY%d", ticker, qtr, year)
	}

	return ticker + "|" + event.EventDate
}

func reportedGroupKeyPortfolio(event PortfolioEvent) string {
	ticker := strings.ToUpper(event.Ticker)

	year, qtr, ok := extractFiscalQuarterFromEvent(event.Ticker, event.Quarter, event.EventDate)
	if ok {
		return fmt.Sprintf("%s|FQ%dY%d", ticker, qtr, year)
	}

	return ticker + "|" + event.EventDate
}

func extractFiscalQuarter(ticker string, quarterField string, eventDate string) (int, int, bool) {
	if q, y, ok := parseQuarterField(quarterField); ok {
		return q, y, true
	}

	date, err := time.Parse("2006-01-02", eventDate)
	if err != nil {
		return 0, 0, false
	}

	q, y := eventDateToFiscalQuarter(ticker, date)
	return q, y, true
}

func extractFiscalQuarterFromEvent(ticker string, quarterField string, eventDate string) (int, int, bool) {
	if q, y, ok := parseQuarterField(quarterField); ok {
		return q, y, true
	}

	date, err := time.Parse("2006-01-02", eventDate)
	if err != nil {
		return 0, 0, false
	}

	q, y := eventDateToFiscalQuarter(ticker, date)
	return q, y, true
}

func parseQuarterField(value string) (int, int, bool) {
	value = strings.ToUpper(strings.TrimSpace(value))
	if value == "" || value == "N/A" || value == "PENDING" || value == "UPCOMING" || value == "NULL" || value == "NONE" {
		return 0, 0, false
	}

	if date, err := time.Parse("2006-01-02", value); err == nil {
		q := (int(date.Month()) + 2) / 3
		return q, date.Year(), true
	}

	cleaned := strings.ReplaceAll(value, "FY", " ")
	cleaned = strings.ReplaceAll(cleaned, "-", " ")
	fields := strings.Fields(cleaned)

	for i, f := range fields {
		if strings.HasPrefix(f, "Q") && len(f) >= 2 {
			qStr := f[1:]
			q, err := strconv.Atoi(qStr)
			if err == nil && q >= 1 && q <= 4 {
				for j, f2 := range fields {
					if i != j && len(f2) == 4 {
						y, err := strconv.Atoi(f2)
						if err == nil && y >= 2000 && y <= 2100 {
							return q, y, true
						}
					}
				}
			}
		}
	}

	for i, f := range fields {
		if len(f) == 4 {
			y, err := strconv.Atoi(f)
			if err == nil && y >= 2000 && y <= 2100 {
				for j, f2 := range fields {
					if i != j && strings.HasPrefix(f2, "Q") && len(f2) >= 2 {
						qStr := f2[1:]
						q, err := strconv.Atoi(qStr)
						if err == nil && q >= 1 && q <= 4 {
							return q, y, true
						}
					}
				}
			}
		}
	}

	return 0, 0, false
}

func eventDateToFiscalQuarter(ticker string, date time.Time) (int, int) {
	fyEnd := fiscalYearEndMonth(ticker)
	fyStartMonth := int(fyEnd)%12 + 1

	month := int(date.Month())
	offset := (month - fyStartMonth + 12) % 12
	qtr := offset/3 + 1

	fiscalYear := date.Year()
	if month < fyStartMonth {
		fiscalYear--
	}

	return qtr, fiscalYear
}

func fiscalYearEndMonth(ticker string) int {
	switch strings.ToUpper(strings.TrimSpace(ticker)) {
	case "BABA":
		return 3
	case "AAPL":
		return 9
	case "NVDA", "CRWD", "SNOW":
		return 1
	default:
		return 12
	}
}

func selectBestReportedEvent(events []Event) Event {
	if len(events) == 1 {
		return events[0]
	}

	bestIdx := 0
	bestScore := scoreReportedEvent(events[0])
	bestPriority := reportedProviderPriority(events[0].Notes)

	for i := 1; i < len(events); i++ {
		score := scoreReportedEvent(events[i])
		priority := reportedProviderPriority(events[i].Notes)

		if score > bestScore || (score == bestScore && priority > bestPriority) {
			bestIdx = i
			bestScore = score
			bestPriority = priority
		}
	}

	result := events[bestIdx]

	for i, event := range events {
		if i == bestIdx {
			continue
		}

		if isMissingQuarter(result.Quarter) && !isMissingQuarter(event.Quarter) {
			result.Quarter = event.Quarter
		}

		if !hasEPSValue(result.EPSEstimate) && hasEPSValue(event.EPSEstimate) {
			result.EPSEstimate = event.EPSEstimate
		}

		if !hasEPSValue(result.EPSActual) && hasEPSValue(event.EPSActual) {
			result.EPSActual = event.EPSActual
		}

		if !reactionValuePresent(result.Reaction1DPct) && reactionValuePresent(event.Reaction1DPct) {
			result.ReactionPct = event.ReactionPct
			result.Reaction1DPct = event.Reaction1DPct
			result.Reaction3DPct = event.Reaction3DPct
			result.Reaction1WPct = event.Reaction1WPct
		} else {
			if !reactionValuePresent(result.Reaction1DPct) && reactionValuePresent(event.Reaction1DPct) {
				result.Reaction1DPct = event.Reaction1DPct
				result.ReactionPct = event.ReactionPct
			}
			if !reactionValuePresent(result.Reaction3DPct) && reactionValuePresent(event.Reaction3DPct) {
				result.Reaction3DPct = event.Reaction3DPct
			}
			if !reactionValuePresent(result.Reaction1WPct) && reactionValuePresent(event.Reaction1WPct) {
				result.Reaction1WPct = event.Reaction1WPct
			}
		}

		result.Notes = mergeReportedNotes(result.Notes, event.Notes)
	}

	return result
}

func selectBestReportedPortfolioEvent(events []PortfolioEvent) PortfolioEvent {
	if len(events) == 1 {
		return events[0]
	}

	bestIdx := 0
	bestScore := scoreReportedPortfolioEvent(events[0])
	bestPriority := reportedProviderPriority(events[0].Notes)

	for i := 1; i < len(events); i++ {
		score := scoreReportedPortfolioEvent(events[i])
		priority := reportedProviderPriority(events[i].Notes)

		if score > bestScore || (score == bestScore && priority > bestPriority) {
			bestIdx = i
			bestScore = score
			bestPriority = priority
		}
	}

	result := events[bestIdx]

	for i, event := range events {
		if i == bestIdx {
			continue
		}

		if isMissingQuarter(result.Quarter) && !isMissingQuarter(event.Quarter) {
			result.Quarter = event.Quarter
		}

		if !hasEPSValue(result.EPSEstimate) && hasEPSValue(event.EPSEstimate) {
			result.EPSEstimate = event.EPSEstimate
		}

		if !hasEPSValue(result.EPSActual) && hasEPSValue(event.EPSActual) {
			result.EPSActual = event.EPSActual
		}

		if !reactionValuePresent(result.Reaction1DPct) && reactionValuePresent(event.Reaction1DPct) {
			result.Reaction1DPct = event.Reaction1DPct
			result.Reaction3DPct = event.Reaction3DPct
			result.Reaction1WPct = event.Reaction1WPct
		} else {
			if !reactionValuePresent(result.Reaction1DPct) && reactionValuePresent(event.Reaction1DPct) {
				result.Reaction1DPct = event.Reaction1DPct
			}
			if !reactionValuePresent(result.Reaction3DPct) && reactionValuePresent(event.Reaction3DPct) {
				result.Reaction3DPct = event.Reaction3DPct
			}
			if !reactionValuePresent(result.Reaction1WPct) && reactionValuePresent(event.Reaction1WPct) {
				result.Reaction1WPct = event.Reaction1WPct
			}
		}

		result.Notes = mergeReportedNotes(result.Notes, event.Notes)
	}

	return result
}

func scoreReportedEvent(event Event) int {
	score := 0

	if hasEPSValue(event.EPSActual) {
		score += 8
	}

	if reactionValuePresent(event.Reaction1DPct) || reactionValuePresent(event.Reaction3DPct) || reactionValuePresent(event.Reaction1WPct) {
		score += 4
	}

	if hasEPSValue(event.EPSEstimate) {
		score += 2
	}

	if canonicalQuarter(event.Quarter) != "" {
		score += 1
	}

	return score
}

func scoreReportedPortfolioEvent(event PortfolioEvent) int {
	score := 0

	if hasEPSValue(event.EPSActual) {
		score += 8
	}

	if reactionValuePresent(event.Reaction1DPct) || reactionValuePresent(event.Reaction3DPct) || reactionValuePresent(event.Reaction1WPct) {
		score += 4
	}

	if hasEPSValue(event.EPSEstimate) {
		score += 2
	}

	if canonicalQuarter(event.Quarter) != "" {
		score += 1
	}

	return score
}

func isMissingQuarter(value string) bool {
	value = strings.TrimSpace(value)
	return value == "" || strings.EqualFold(value, "n/a") || strings.EqualFold(value, "pending") || strings.EqualFold(value, "null") || strings.EqualFold(value, "none")
}

func reactionValuePresent(value string) bool {
	value = strings.TrimSpace(value)
	return value != "" && !strings.EqualFold(value, "n/a") && !strings.EqualFold(value, "pending")
}

func mergeReportedNotes(primary string, secondary string) string {
	primary = strings.TrimSpace(primary)
	secondary = strings.TrimSpace(secondary)

	if secondary == "" || primary == secondary {
		return primary
	}
	if primary == "" {
		return secondary
	}
	if strings.Contains(primary, secondary) || strings.Contains(secondary, primary) {
		return primary
	}

	return primary + " | " + secondary
}

func reportedProviderPriority(notes string) int {
	notes = strings.ToLower(strings.TrimSpace(notes))
	switch {
	case strings.Contains(notes, "earningsapi"):
		return 100
	case strings.Contains(notes, "alpha vantage"):
		return 90
	case strings.Contains(notes, "api ninjas"):
		return 80
	case strings.Contains(notes, "twelve data"):
		return 70
	case strings.Contains(notes, "fmp"):
		return 60
	case strings.Contains(notes, "finnhub"):
		return 10
	default:
		return 0
	}
}

func sortReportedEventsDesc(events []Event) {
	sort.SliceStable(events, func(i, j int) bool {
		return parseDate(events[i].EventDate).After(parseDate(events[j].EventDate))
	})
}

func sortUpcomingEventsAsc(events []Event) {
	sort.SliceStable(events, func(i, j int) bool {
		return parseDate(events[i].EventDate).Before(parseDate(events[j].EventDate))
	})
}

func sortReportedPortfolioEventsDesc(events []PortfolioEvent) {
	sort.SliceStable(events, func(i, j int) bool {
		return parseDate(events[i].EventDate).After(parseDate(events[j].EventDate))
	})
}

func sortUpcomingPortfolioEventsAsc(events []PortfolioEvent) {
	sort.SliceStable(events, func(i, j int) bool {
		return parseDate(events[i].EventDate).Before(parseDate(events[j].EventDate))
	})
}

func setUpcomingQuarter[T any](best *T, quarter string, adapter upcomingAdapter[T]) {
	switch target := any(best).(type) {
	case *Event:
		target.Quarter = quarter
	case *PortfolioEvent:
		target.Quarter = quarter
	}
}

func setUpcomingEPSEstimate[T any](best *T, estimate string, adapter upcomingAdapter[T]) {
	switch target := any(best).(type) {
	case *Event:
		target.EPSEstimate = estimate
	case *PortfolioEvent:
		target.EPSEstimate = estimate
	}
}

func canonicalQuarter(value string) string {
	value = strings.ToUpper(strings.TrimSpace(value))
	if value == "" || value == "N/A" || value == "PENDING" || value == "UPCOMING" {
		return ""
	}

	return strings.Join(strings.Fields(value), " ")
}

func hasEPSValue(value string) bool {
	value = strings.TrimSpace(value)
	return value != "" && !strings.EqualFold(value, "n/a") && !strings.EqualFold(value, "pending")
}

func isConfirmedUpcoming(notes string) bool {
	notes = strings.ToLower(strings.TrimSpace(notes))
	if notes == "" {
		return false
	}

	return !strings.Contains(notes, "upcoming") && !strings.Contains(notes, "estimated")
}

func providerPriority(notes string) int {
	notes = strings.ToLower(strings.TrimSpace(notes))
	switch {
	case strings.Contains(notes, "earningsapi"):
		return 100
	case strings.Contains(notes, "alpha vantage"):
		return 90
	case strings.Contains(notes, "api ninjas"):
		return 80
	case strings.Contains(notes, "twelve data"):
		return 70
	case strings.Contains(notes, "fmp"):
		return 60
	case strings.Contains(notes, "finnhub"):
		return 40
	default:
		return 10
	}
}

func isFutureEventDate(value string) bool {
	eventDate := parseDate(value)
	if eventDate.IsZero() {
		return false
	}

	return eventDate.After(time.Now().Truncate(24 * time.Hour))
}

func parseDate(value string) time.Time {
	parsed, err := time.Parse("2006-01-02", strings.TrimSpace(value))
	if err != nil {
		return time.Time{}
	}

	return parsed
}

func parseTimestamp(value string) time.Time {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}
	}

	for _, layout := range []string{"2006-01-02 15:04:05", time.RFC3339, time.RFC3339Nano} {
		parsed, err := time.ParseInLocation(layout, value, time.Local)
		if err == nil {
			return parsed
		}
	}

	return time.Time{}
}

func absDuration(value time.Duration) time.Duration {
	if value < 0 {
		return -value
	}

	return value
}

func logDedupedEvents(label string, beforeEvents []Event, afterEvents []Event) {
	beforeByTicker := map[string]int{}
	afterByTicker := map[string]int{}
	for _, event := range beforeEvents {
		beforeByTicker[strings.ToUpper(strings.TrimSpace(event.Ticker))]++
	}
	for _, event := range afterEvents {
		afterByTicker[strings.ToUpper(strings.TrimSpace(event.Ticker))]++
	}

	for ticker, before := range beforeByTicker {
		after := afterByTicker[ticker]
		if before > after {
			log.Printf("%s deduped ticker=%s before=%d after=%d", label, ticker, before, after)
		}
	}
}

func logDedupedPortfolioEvents(beforeEvents []PortfolioEvent, afterEvents []PortfolioEvent) {
	beforeByTicker := map[string]int{}
	afterByTicker := map[string]int{}
	for _, event := range beforeEvents {
		beforeByTicker[strings.ToUpper(strings.TrimSpace(event.Ticker))]++
	}
	for _, event := range afterEvents {
		afterByTicker[strings.ToUpper(strings.TrimSpace(event.Ticker))]++
	}

	for ticker, before := range beforeByTicker {
		after := afterByTicker[ticker]
		if before > after {
			log.Printf("calendar rows deduped ticker=%s before=%d after=%d", ticker, before, after)
		}
	}
}

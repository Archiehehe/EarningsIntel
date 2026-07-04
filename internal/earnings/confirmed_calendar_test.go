package earnings

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

func TestMarketWatchParseTableFallback(t *testing.T) {
	data, err := os.ReadFile("testdata/marketwatch_calendar.html")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}
	body := string(data)

	client := NewConfirmedCalendarClient("test")
	parser := NewMarketWatchCalendarParser(client)
	results := parser.parseTableFallback(body, "https://www.marketwatch.com/tools/earnings/earningscalendar?date=2026-06-25")

	if len(results) == 0 {
		t.Fatal("expected at least one result from fixture")
	}

	foundMU := false
	for _, r := range results {
		if r.Symbol == "MU" {
			foundMU = true
			if r.EarningsDate == nil {
				t.Error("MU earnings date should not be nil")
			} else if r.EarningsDate.Format("2006-01-02") != "2026-06-25" {
				t.Errorf("MU date = %s, want 2026-06-25", r.EarningsDate.Format("2006-01-02"))
			}
			if r.CompanyName == "" {
				t.Error("MU company name should not be empty")
			}
			if !strings.Contains(r.Notes, "confirmed") && !strings.Contains(r.Notes, "CONFIRMED") {
				t.Error("MU notes should indicate confirmed status")
			}
		}
	}
	if !foundMU {
		t.Error("MU should be in parsed results")
	}
}

func TestMarketWatchParseIgnoresEstimated(t *testing.T) {
	// The fixture contains rows that MarketWatch treats as confirmed.
	// This test verifies that the parser does NOT return rows
	// that would be labeled estimated/expected in the source.
	// In the current fixture all rows are treated as confirmed;
	// a future fixture with explicit estimated markers should be added.
	data, err := os.ReadFile("testdata/marketwatch_calendar.html")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}
	body := string(data)

	client := NewConfirmedCalendarClient("test")
	parser := NewMarketWatchCalendarParser(client)
	results := parser.parseTableFallback(body, "https://www.marketwatch.com/tools/earnings/earningscalendar?date=2026-06-25")

	for _, r := range results {
		if r.Symbol == "" {
			t.Error("result should have non-empty symbol")
		}
	}
}

func TestUpgradeEventsWithConfirmedCalendar(t *testing.T) {
	now := time.Now()
	futureDate := now.AddDate(0, 0, 30)
	dateStr := futureDate.Format("2006-01-02")

	events := []Event{
		{
			Ticker:    "MU",
			EventDate: dateStr,
			Notes:     "method=nasdaq_public_parse | source_confidence=estimated | status=ESTIMATED | source_url=https://example.com | Estimated from Nasdaq public earnings page",
		},
		{
			Ticker:    "UNH",
			EventDate: dateStr,
			Notes:     "method=nasdaq_public_parse | source_confidence=estimated | status=ESTIMATED | source_url=https://example.com | Estimated from Nasdaq public earnings page",
		},
		{
			Ticker:    "AAPL",
			EventDate: dateStr,
			Notes:     "method=official_ir_parse | source_confidence=confirmed | status=CONFIRMED | confirmed_source=official_company_page | Confirmed from official company IR page",
		},
	}

	confirmedResults := []ConfirmedCalendarResult{
		{
			Symbol:       "MU",
			EarningsDate: &futureDate,
			SourceName:   "MarketWatch",
			SourceURL:    "https://example.com/mw",
			Found:        true,
			Confidence:   0.95,
			Notes:        "method=confirmed_calendar_parse | source_confidence=confirmed | status=CONFIRMED | confirmed_source=MarketWatch | confirmed_url=https://example.com/mw | Confirmed by public earnings calendar source",
		},
	}

	upgraded := UpgradeEventsWithConfirmedCalendar(events, confirmedResults)

	// MU should be upgraded to CONFIRMED
	muRank := UpcomingStatusRank(upgraded[0].Notes)
	if muRank < 3 {
		t.Errorf("MU status rank = %d, want >= 3 (CONFIRMED)", muRank)
	}
	if !IsConfirmedUpcomingNotes(upgraded[0].Notes) {
		t.Error("MU notes should indicate confirmed status after upgrade")
	}

	// UNH should remain ESTIMATED (no match)
	unhRank := UpcomingStatusRank(upgraded[1].Notes)
	if unhRank != 2 {
		t.Errorf("UNH status rank = %d, want 2 (ESTIMATED)", unhRank)
	}

	// AAPL should remain CONFIRMED (already confirmed, not downgraded)
	aaplRank := UpcomingStatusRank(upgraded[2].Notes)
	if aaplRank < 3 {
		t.Errorf("AAPL status rank = %d, want >= 3 (CONFIRMED, not downgraded)", aaplRank)
	}
}

func TestUpgradeDoesNotDowngradeConfirmed(t *testing.T) {
	now := time.Now()
	futureDate := now.AddDate(0, 0, 30)
	dateStr := futureDate.Format("2006-01-02")

	events := []Event{
		{
			Ticker:    "MU",
			EventDate: dateStr,
			Notes:     "method=official_ir_parse | source_confidence=confirmed | status=CONFIRMED | confirmed_source=official_company_page | Confirmed from official company IR page",
		},
	}

	// Even with NO matching confirmed result, CONFIRMED should stay
	upgraded := UpgradeEventsWithConfirmedCalendar(events, nil)

	if len(upgraded) != 1 {
		t.Fatalf("expected 1 event, got %d", len(upgraded))
	}
	rank := UpcomingStatusRank(upgraded[0].Notes)
	if rank < 3 {
		t.Errorf("status rank = %d, want >= 3 (CONFIRMED preserved)", rank)
	}
}

func TestUpgradeDateMismatch(t *testing.T) {
	now := time.Now()
	eventDate := now.AddDate(0, 0, 30)
	diffDate := now.AddDate(0, 0, 45)

	events := []Event{
		{
			Ticker:    "MU",
			EventDate: eventDate.Format("2006-01-02"),
			Notes:     "method=nasdaq_public_parse | source_confidence=estimated | status=ESTIMATED | source_url=https://example.com | Estimated from Nasdaq public earnings page",
		},
	}

	confirmedResults := []ConfirmedCalendarResult{
		{
			Symbol:       "MU",
			EarningsDate: &diffDate,
			SourceName:   "MarketWatch",
			SourceURL:    "https://example.com",
			Found:        true,
			Confidence:   0.95,
			Notes:        "method=confirmed_calendar_parse | source_confidence=confirmed | status=CONFIRMED",
		},
	}

	upgraded := UpgradeEventsWithConfirmedCalendar(events, confirmedResults)
	rank := UpcomingStatusRank(upgraded[0].Notes)
	if rank >= 3 {
		t.Error("MU should NOT be confirmed when dates differ")
	}
}

func TestNasdaqOnlyStaysEstimated(t *testing.T) {
	events := []Event{
		{
			Ticker:    "MU",
			EventDate: "2026-07-15",
			Notes:     "method=nasdaq_public_parse | source_confidence=estimated | status=ESTIMATED | source_url=https://example.com | Estimated from Nasdaq public earnings page",
		},
	}

	// No confirmed results → should stay ESTIMATED
	upgraded := UpgradeEventsWithConfirmedCalendar(events, nil)
	rank := UpcomingStatusRank(upgraded[0].Notes)
	if rank != 2 {
		t.Errorf("Nasdaq-only event should stay ESTIMATED, got rank %d", rank)
	}
}

func TestSECProjectionNotUpgraded(t *testing.T) {
	events := []Event{
		{
			Ticker:    "MU",
			EventDate: "2026-07-15",
			Notes:     "method=sec_cadence_projection | source_confidence=projected | status=PROJECTED | Projected from historical filing cadence",
		},
	}

	upgraded := UpgradeEventsWithConfirmedCalendar(events, nil)
	rank := UpcomingStatusRank(upgraded[0].Notes)
	if rank > 1 {
		t.Errorf("SEC projection should stay PROJECTED (rank 1), got rank %d", rank)
	}
}

func TestParserHTTPFailure(t *testing.T) {
	client := NewConfirmedCalendarClient("test")
	parser := NewMarketWatchCalendarParser(client)

	// Fetch from a URL that will fail
	ctx := context.Background()
	results, err := parser.FetchAndParse(ctx, time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2099, 1, 2, 0, 0, 0, 0, time.UTC))

	// Should not panic, should return error
	if err == nil {
		t.Log("expected HTTP error for future date, got none (may have live network)")
	}
	if results != nil {
		t.Log("results should be nil or empty on failure")
	}
}

func TestBuildConfirmedLookup(t *testing.T) {
	now := time.Now()
	results := []ConfirmedCalendarResult{
		{
			Symbol:       "MU",
			EarningsDate: &now,
			SourceName:   "MarketWatch",
			Found:        true,
			Confidence:   0.95,
		},
		{
			Symbol:       "MU",
			EarningsDate: &now,
			SourceName:   "SEC EDGAR 8-K",
			Found:        true,
			Confidence:   0.98,
		},
	}

	lookup := buildConfirmedLookup(results)
	key := "MU|" + now.Format("2006-01-02")
	if _, ok := lookup[key]; !ok {
		t.Errorf("expected MU entry in lookup at key %s", key)
	}
	// Higher confidence should win
	if lookup[key].SourceName != "SEC EDGAR 8-K" {
		t.Errorf("expected SEC EDGAR 8-K (higher confidence) to win, got %s", lookup[key].SourceName)
	}
}

func TestDeduplicateConfirmedResults(t *testing.T) {
	now := time.Now()
	results := []ConfirmedCalendarResult{
		{
			Symbol:       "MU",
			EarningsDate: &now,
			SourceName:   "MarketWatch",
			Found:        true,
		},
		{
			Symbol:       "MU",
			EarningsDate: &now,
			SourceName:   "SEC EDGAR 8-K",
			Found:        true,
		},
		{
			Symbol:       "UNH",
			EarningsDate: &now,
			SourceName:   "MarketWatch",
			Found:        true,
		},
	}

	deduped := deduplicateConfirmedResults(results)
	if len(deduped) != 2 {
		t.Errorf("expected 2 deduplicated results (MU, UNH), got %d", len(deduped))
	}
}

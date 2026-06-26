test_that("earnings merge priority ranks CONFIRMED above ESTIMATED and PROJECTED", {
  backup <- backup_stores()
  on.exit(restore_stores(backup), add = TRUE)
  rows <- tibble::tibble(
    symbol = c("MU", "MU", "MU"),
    company_name = "Micron",
    event_date = as.character(Sys.Date() + c(20, 21, 22)),
    eps_estimate = c("", "2.00", "2.20"),
    event_status = c("PROJECTED", "ESTIMATED", "CONFIRMED"),
    confidence_status = c("LOW", "MEDIUM", "HIGH"),
    source_provider = c("projection_engine", "nasdaq_parser", "company_ir"),
    source_url = "",
    notes = "",
    fetched_at = format(Sys.time(), "%Y-%m-%d %H:%M:%S"),
    source_conflict = "FALSE"
  )
  merged <- merge_earnings_events(rows)
  expect_equal(nrow(merged), 1)
  expect_equal(merged$event_status, "CONFIRMED")
})

test_that("reported merge keeps best row and preserves zero actual EPS", {
  rows <- tibble::tibble(
    symbol = c("MU", "MU"),
    company_name = "Micron",
    report_date = "2026-06-25",
    fiscal_quarter = "Q2 FY2026",
    eps_estimate = c("", "0"),
    eps_actual = c("", "0"),
    beat_miss = c("", "Meet"),
    surprise_pct = c("", "0"),
    source_provider = c("weak", "fmp_earnings"),
    source_url = "",
    fetched_at = format(Sys.time(), "%Y-%m-%d %H:%M:%S")
  )
  merged <- merge_reported_events(rows)
  expect_equal(nrow(merged), 1)
  expect_equal(merged$eps_actual, "0")
  expect_equal(merged$source_provider, "fmp_earnings")
})

test_that("reported merge fills estimate and actual across nearby provider dates", {
  rows <- tibble::tibble(
    symbol = c("AAPL", "AAPL"),
    company_name = c("Apple Inc.", "Apple Inc."),
    report_date = c("2026-04-30", "2026-05-01"),
    fiscal_quarter = c("Q2 FY2026", "Q2 FY2026"),
    eps_estimate = c("1.45", ""),
    eps_actual = c("", "1.6"),
    beat_miss = c("", ""),
    surprise_pct = c("", ""),
    source_provider = c("nasdaq_calendar_api_reported", "sec_companyfacts"),
    source_url = "",
    fetched_at = format(Sys.time(), "%Y-%m-%d %H:%M:%S")
  )
  merged <- merge_reported_events(rows)
  expect_equal(nrow(merged), 1)
  expect_equal(merged$eps_estimate, "1.45")
  expect_equal(merged$eps_actual, "1.6")
  expect_equal(merged$beat_miss, "Beat")
})

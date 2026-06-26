test_that("earnings refresh preserves cached upcoming rows when providers return no rows", {
  backup <- backup_stores()
  on.exit(restore_stores(backup), add = TRUE)

  write_store("portfolio", tibble::tibble(
    symbol = "MU",
    company_name = "Micron",
    asset_type = "operating_company",
    exchange = "",
    cik = "",
    notes = "",
    added_at = "2026-01-01 00:00:00",
    updated_at = "2026-01-01 00:00:00"
  ))
  write_store("upcoming_earnings", tibble::tibble(
    symbol = "MU",
    company_name = "Micron",
    event_date = as.character(Sys.Date() + 10),
    eps_estimate = "1.23",
    event_status = "ESTIMATED",
    confidence_status = "MEDIUM",
    source_provider = "cache",
    source_url = "",
    notes = "",
    fetched_at = "2026-01-01 00:00:00",
    source_conflict = "FALSE"
  ))

  old <- mget(
    c(
      "fetch_optional_api_upcoming",
      "fetch_marketwatch_upcoming",
      "fetch_nasdaq_upcoming",
      "fetch_nasdaq_reported_calendar_api",
      "fetch_optional_api_reported",
      "fetch_sec_reported",
      "refresh_reactions_for_symbols",
      "metadata_for_symbols",
      "refresh_forecast_symbols"
    ),
    envir = globalenv()
  )
  on.exit(list2env(old, envir = globalenv()), add = TRUE)
  assign("fetch_optional_api_upcoming", function(symbols) empty_upcoming_rows(), envir = globalenv())
  assign("fetch_marketwatch_upcoming", function(symbols) empty_upcoming_rows(), envir = globalenv())
  assign("fetch_nasdaq_upcoming", function(symbols, ...) empty_upcoming_rows(), envir = globalenv())
  assign("fetch_nasdaq_reported_calendar_api", function(symbols) empty_reported_rows(), envir = globalenv())
  assign("fetch_optional_api_reported", function(symbols) empty_reported_rows(), envir = globalenv())
  assign("fetch_sec_reported", function(symbols) empty_reported_rows(), envir = globalenv())
  assign("refresh_reactions_for_symbols", function(symbols, ...) 0L, envir = globalenv())
  assign("metadata_for_symbols", function(symbols) tibble::tibble(), envir = globalenv())
  forecast_called <- FALSE
  assign("refresh_forecast_symbols", function(symbols) {
    forecast_called <<- TRUE
    list(status = "ok", title = "", message = "")
  }, envir = globalenv())

  refresh_earnings_scope("portfolio")
  rows <- read_store("upcoming_earnings")
  expect_equal(nrow(rows), 1)
  expect_equal(rows$symbol, "MU")
  expect_equal(rows$source_provider, "cache")
  expect_false(forecast_called)
})

test_that("optional reported refresh is deep for research and capped for broad scopes", {
  rows <- tibble::tibble(
    symbol = c("AAA", "BBB"),
    company_name = c("A", "B"),
    report_date = as.character(Sys.Date() - 10),
    fiscal_quarter = "",
    eps_estimate = "",
    eps_actual = "1",
    beat_miss = "",
    surprise_pct = "",
    source_provider = "nasdaq_calendar_api_reported",
    source_url = "",
    fetched_at = format(Sys.time(), "%Y-%m-%d %H:%M:%S")
  )
  symbols <- c("AAA", "BBB", "CCC", "DDD")
  old_limit <- Sys.getenv("EI_OPTIONAL_REPORTED_LIMIT", unset = NA_character_)
  on.exit({
    if (is.na(old_limit)) Sys.unsetenv("EI_OPTIONAL_REPORTED_LIMIT") else Sys.setenv(EI_OPTIONAL_REPORTED_LIMIT = old_limit)
  }, add = TRUE)
  Sys.setenv(EI_OPTIONAL_REPORTED_LIMIT = "1")
  expect_equal(optional_reported_symbols_for_refresh(symbols, rows, "portfolio"), "CCC")
  expect_equal(optional_reported_symbols_for_refresh("MU", empty_reported_rows(), "research"), "MU")
})

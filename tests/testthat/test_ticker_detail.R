test_that("ticker detail history max follows settings", {
  backup <- backup_stores()
  on.exit(restore_stores(backup), add = TRUE)
  dates <- seq(Sys.Date() - 30, by = "-3 months", length.out = 20)
  write_store("reported_earnings", tibble::tibble(
    symbol = rep("MU", 20),
    company_name = "Micron",
    report_date = as.character(dates),
    fiscal_quarter = paste0("Q", rep(1:4, length.out = 20)),
    eps_estimate = "1",
    eps_actual = "1",
    beat_miss = "Meet",
    surprise_pct = "0",
    source_provider = "cache",
    source_url = "",
    fetched_at = format(Sys.time(), "%Y-%m-%d %H:%M:%S")
  ))
  detail <- get_ticker_detail("MU")
  expect_lte(nrow(detail$reported), read_settings()$ticker_history_quarters)
})

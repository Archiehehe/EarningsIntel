test_that("projection engine labels projected dates with low confidence", {
  backup <- backup_stores()
  on.exit(restore_stores(backup), add = TRUE)
  write_store("reported_earnings", tibble::tibble(
    symbol = "MU",
    company_name = "Micron",
    report_date = as.character(Sys.Date() - 20),
    fiscal_quarter = "Q1",
    eps_estimate = "1",
    eps_actual = "1.2",
    beat_miss = "Beat",
    surprise_pct = "20",
    source_provider = "cache",
    source_url = "",
    fetched_at = format(Sys.time(), "%Y-%m-%d %H:%M:%S")
  ))
  row <- project_next_earning("MU")
  expect_equal(row$event_status, "PROJECTED")
  expect_equal(row$confidence_status, "LOW")
  expect_equal(row$source_provider, "projection_engine")
})

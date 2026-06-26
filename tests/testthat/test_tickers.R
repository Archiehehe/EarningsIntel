test_that("ticker normalization handles mixed separators and rejects obvious invalid strings", {
  expect_equal(normalize_tickers("mu, nvda\tBRK.B\nfoo-bar bad/string 123"), c("MU", "NVDA", "BRK.B", "FOO-BAR"))
})

test_that("company resolver falls back to Unresolved for invalid input", {
  resolved <- resolve_company("bad/string")
  expect_equal(resolved$company_name, "Unresolved")
})

test_that("ticker pills are generated consistently", {
  pill <- as.character(ui_ticker_pill("mu"))
  expect_match(pill, "ticker-pill")
  expect_match(pill, "data-symbol=\"MU\"")
  expect_match(pill, ">MU<")
})

test_that("ticker click route support exists in app JavaScript", {
  app <- paste(readLines(file.path(project_root, "app.R"), warn = FALSE), collapse = "\n")
  expect_match(app, "ticker_pill_clicked", fixed = TRUE)
  expect_match(app, "updateQueryString", fixed = TRUE)
  expect_match(app, "/ticker/", fixed = TRUE)
})

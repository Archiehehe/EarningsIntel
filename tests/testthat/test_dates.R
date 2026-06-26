test_that("date parser accepts common public date formats", {
  expect_equal(parse_provider_date("2026-07-15"), as.Date("2026-07-15"))
  expect_equal(parse_provider_date("Jul 15, 2026"), as.Date("2026-07-15"))
})

test_that("date parser rejects unknown and provider error strings", {
  expect_true(is.na(parse_provider_date("")))
  expect_true(is.na(parse_provider_date("TBA")))
  expect_true(is.na(parse_provider_date("TBD")))
  expect_true(is.na(parse_provider_date("error: forbidden")))
})

test_that("calendar windows use 90 day defaults", {
  settings <- read_settings()
  expect_equal(as.integer(calendar_upcoming_window(settings$calendar_upcoming_days)[[2]] - Sys.Date()), 90)
  expect_equal(as.integer(Sys.Date() - calendar_reported_window(settings$calendar_reported_days)[[1]]), 90)
})

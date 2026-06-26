test_that("reaction calculation ignores missing prices and never treats NA as zero", {
  prices <- tibble::tibble(
    date = as.character(Sys.Date() + c(0, 1, 3, 7)),
    close = c("100", NA, "110", "120")
  )
  expect_true(is.na(reaction_for_window(prices, Sys.Date(), 1)))
  expect_equal(reaction_for_window(prices, Sys.Date(), 3), 10)
})

test_that("1W reaction uses five trading sessions", {
  event_date <- as.Date("2026-01-02")
  prices <- tibble::tibble(
    date = as.character(event_date + 0:5),
    close = c("100", "101", "102", "103", "104", "110")
  )
  expect_equal(reaction_for_window(prices, event_date, 5), 10)
})

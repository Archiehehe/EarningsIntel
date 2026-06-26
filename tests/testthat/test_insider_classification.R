test_that("insider transaction classification handles SEC codes", {
  expect_true(classify_insider_transaction("P")$is_open_market)
  expect_true(classify_insider_transaction("P")$is_buy)
  expect_true(classify_insider_transaction("S")$is_sell)
  for (code in c("A", "M", "F", "D", "G")) {
    expect_false(classify_insider_transaction(code)$is_open_market)
    expect_false(classify_insider_transaction(code)$is_buy)
    expect_false(classify_insider_transaction(code)$is_sell)
  }
})

test_that("transaction value equals shares times price when both exist", {
  shares <- clean_provider_numeric("10")
  price <- clean_provider_numeric("2.50")
  expect_equal(shares * price, 25)
})

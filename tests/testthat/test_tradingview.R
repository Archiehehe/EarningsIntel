test_that("TradingView symbol routing handles common exchange cases", {
  expect_equal(tradingview_symbol("JPM", "N"), "NYSE:JPM")
  expect_equal(tradingview_symbol("TSM", ""), "NYSE:TSM")
  expect_equal(tradingview_symbol("MSFT", ""), "NASDAQ:MSFT")
})

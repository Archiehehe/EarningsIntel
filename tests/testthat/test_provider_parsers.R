test_that("Nasdaq parser returns sanitized upcoming rows from visible table HTML", {
  html <- "<table><tr><th>Symbol</th><th>Company</th><th>Earnings Date</th><th>EPS Estimate</th></tr><tr><td>MU</td><td>Micron</td><td>Jul 15, 2026</td><td>$2.59</td></tr></table>"
  rows <- parse_nasdaq_earnings_html(html)
  expect_equal(rows$symbol, "MU")
  expect_equal(rows$source_provider, "nasdaq_parser")
  expect_equal(rows$event_status, "ESTIMATED")
  expect_equal(rows$confidence_status, "MEDIUM")
  expect_equal(rows$eps_estimate, "2.59")
})

test_that("MarketWatch parser fails closed on provider error text", {
  rows <- parse_marketwatch_earnings_html("<html>premium subscribers only</html>")
  expect_equal(nrow(rows), 0)
})

test_that("Nasdaq symbol parser extracts date and EPS from public page shape", {
  html <- '<html><head><title>Micron Technology (MU) Earnings Report Date</title></head><body>{"nextEarningsDate":"2026-07-15","epsEstimate":"2.59"}</body></html>'
  rows <- parse_nasdaq_symbol_page("MU", html, "https://example.test")
  expect_equal(rows$symbol, "MU")
  expect_equal(rows$event_date, "2026-07-15")
  expect_equal(rows$eps_estimate, "2.59")
  expect_equal(rows$source_provider, "nasdaq_parser")
})

test_that("Nasdaq calendar API parser extracts no-key upcoming rows", {
  body <- '{"data":{"rows":[{"symbol":"MU","name":"Micron Technology","epsForecast":"$2.59"}]}}'
  rows <- parse_nasdaq_calendar_api_response(body, "2026-07-15", "https://api.nasdaq.com/api/calendar/earnings?date=2026-07-15")
  expect_equal(rows$symbol, "MU")
  expect_equal(rows$event_date, "2026-07-15")
  expect_equal(rows$eps_estimate, "2.59")
  expect_equal(rows$source_provider, "nasdaq_calendar_api")
})

test_that("Nasdaq reported calendar API parser extracts estimate, actual, and beat miss", {
  body <- '{"data":{"rows":[{"symbol":"AAPL","name":"Apple Inc.","epsForecast":"$1.45","eps":"$1.60","surprise":"10.34%","fiscalQuarterEnding":"Mar/2026"}]}}'
  rows <- parse_nasdaq_reported_calendar_api_response(body, "2026-04-30", "https://api.nasdaq.com/api/calendar/earnings?date=2026-04-30")
  expect_equal(rows$symbol, "AAPL")
  expect_equal(rows$report_date, "2026-04-30")
  expect_equal(rows$eps_estimate, "1.45")
  expect_equal(rows$eps_actual, "1.6")
  expect_equal(rows$beat_miss, "Beat")
  expect_equal(rows$source_provider, "nasdaq_calendar_api_reported")
})

test_that("MarketBeat forecast URLs and external URLs are normalized safely", {
  expect_equal(marketbeat_forecast_url("TSM", ""), "https://www.marketbeat.com/stocks/NYSE/TSM/forecast/")
  expect_equal(normalize_external_url("www.example.com/news"), "https://www.example.com/news")
  expect_equal(normalize_external_url("/relative/news"), "")
})

test_that("flexible reported parser handles nested earnings rows", {
  rows <- reported_rows_from_flexible("MU", list(list(symbol = "MU", reportDate = "2026-06-25", epsEstimate = "1.00", epsActual = "1.20")), "test_provider")
  expect_equal(rows$symbol, "MU")
  expect_equal(rows$report_date, "2026-06-25")
  expect_equal(rows$beat_miss, "Beat")
  expect_equal(rows$surprise_pct, "20")
})

test_that("Nasdaq insider parser extracts buy and sell activity from public table", {
  html <- paste0(
    "<table>",
    "<tr><th>Insider</th><th>Relation</th><th>Last Date</th><th>Transaction Type</th><th>Shares Traded</th><th>Last Price</th><th>Value</th></tr>",
    "<tr><td>Jane Doe</td><td>CFO</td><td>Jun 20, 2026</td><td>Sale</td><td>1,000</td><td>$25.50</td><td>$25,500</td></tr>",
    "<tr><td>John Roe</td><td>Director</td><td>Jun 21, 2026</td><td>Purchase</td><td>200</td><td>$20.00</td><td>$4,000</td></tr>",
    "</table>"
  )
  rows <- parse_nasdaq_insider_activity_page("MU", html, "https://www.nasdaq.com/market-activity/stocks/mu/insider-activity")

  expect_equal(nrow(rows), 2)
  expect_equal(rows$symbol, c("MU", "MU"))
  expect_equal(rows$transaction_code, c("S", "P"))
  expect_equal(rows$is_sell, c("TRUE", "FALSE"))
  expect_equal(rows$is_buy, c("FALSE", "TRUE"))
  expect_equal(rows$is_open_market, c("TRUE", "TRUE"))
  expect_equal(rows$shares, c("1000", "200"))
  expect_equal(rows$price, c("25.5", "20"))
  expect_equal(rows$transaction_value, c("25500", "4000"))
})

test_that("SEC ownership XML parser extracts Form 4 transactions", {
  xml <- paste0(
    '<?xml version="1.0"?><ownershipDocument>',
    '<reportingOwner><reportingOwnerId><rptOwnerName>Jane Doe</rptOwnerName></reportingOwnerId>',
    '<reportingOwnerRelationship><isDirector>1</isDirector><officerTitle>CFO</officerTitle></reportingOwnerRelationship></reportingOwner>',
    '<nonDerivativeTable><nonDerivativeTransaction>',
    '<transactionDate><value>2026-06-15</value></transactionDate>',
    '<transactionCoding><transactionCode>S</transactionCode></transactionCoding>',
    '<transactionAmounts><transactionShares><value>1000</value></transactionShares><transactionPricePerShare><value>25.5</value></transactionPricePerShare></transactionAmounts>',
    '</nonDerivativeTransaction></nonDerivativeTable>',
    '</ownershipDocument>'
  )
  rows <- parse_ownership_xml("TER", xml, "https://www.sec.gov/test.xml", "2026-06-16")
  expect_equal(nrow(rows), 1)
  expect_equal(rows$insider_name, "Jane Doe")
  expect_equal(rows$transaction_code, "S")
  expect_equal(rows$shares, "1000")
  expect_equal(rows$price, "25.5")
  expect_equal(rows$transaction_value, "25500")
})

test_that("insider source labels distinguish Nasdaq and SEC rows", {
  expect_equal(insider_source_label("https://www.nasdaq.com/market-activity/stocks/mu/insider-activity"), "Nasdaq insider activity")
  expect_equal(insider_source_label("https://www.sec.gov/Archives/edgar/data/1/filing.xml"), "SEC filing")
})

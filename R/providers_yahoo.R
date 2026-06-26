fetch_yahoo_prices <- function(symbol, start = Sys.Date() - 180, end = Sys.Date()) {
  symbol <- normalize_tickers(symbol)
  if (!length(symbol)) return(tibble::tibble())
  sym <- symbol[[1]]
  period1 <- as.integer(as.POSIXct(as.Date(start)))
  period2 <- as.integer(as.POSIXct(as.Date(end) + 1))
  url <- paste0(
    "https://query1.finance.yahoo.com/v8/finance/chart/",
    utils::URLencode(sym, reserved = TRUE),
    "?period1=", period1,
    "&period2=", period2,
    "&interval=1d"
  )
  response <- safe_get(url, timeout = 6)
  if (!is_successful_response(response)) return(tibble::tibble())
  parse_yahoo_chart(sym, httr2::resp_body_string(response), start, end)
}

fetch_yahoo_prices_many <- function(symbols, start = Sys.Date() - 180, end = Sys.Date()) {
  symbols <- normalize_tickers(symbols)
  if (!length(symbols)) return(tibble::tibble())
  period1 <- as.integer(as.POSIXct(as.Date(start)))
  period2 <- as.integer(as.POSIXct(as.Date(end) + 1))
  urls <- stats::setNames(
    paste0(
      "https://query1.finance.yahoo.com/v8/finance/chart/",
      utils::URLencode(symbols, reserved = TRUE),
      "?period1=", period1,
      "&period2=", period2,
      "&interval=1d"
    ),
    symbols
  )
  responses <- fetch_urls_parallel(urls, timeout = 6, max_active = 12)
  purrr::map_dfr(symbols, function(sym) {
    response <- responses[[sym]] %||% NULL
    if (!is_successful_response(response)) return(tibble::tibble())
    parse_yahoo_chart(sym, httr2::resp_body_string(response), start, end)
  })
}

parse_yahoo_chart <- function(symbol, body, start, end) {
  payload <- tryCatch(jsonlite::fromJSON(body, simplifyVector = FALSE), error = function(e) NULL)
  if (is.null(payload)) return(tibble::tibble())
  result <- payload$chart$result
  if (!length(result)) return(tibble::tibble())
  meta <- result[[1]]
  timestamps <- meta$timestamp %||% list()
  quotes <- meta$indicators$quote
  if (!length(quotes)) return(tibble::tibble())
  quote <- quotes[[1]]
  closes <- quote$close %||% list()
  if (!length(timestamps) || length(closes) != length(timestamps)) return(tibble::tibble())

  purrr::map2_dfr(seq_along(timestamps), timestamps, function(i, ts) {
    if (is.null(closes[[i]])) return(tibble::tibble())
    close_val <- suppressWarnings(as.numeric(closes[[i]]))
    if (is.na(close_val)) return(tibble::tibble())
    date <- as.Date(as.POSIXct(ts, origin = "1970-01-01"))
    if (date < as.Date(start) || date > as.Date(end)) return(tibble::tibble())
    tibble::tibble(
      symbol = symbol,
      date = as.character(date),
      close = as.character(round(close_val, 4)),
      source_provider = "yahoo_chart_price_fallback",
      fetched_at = format(Sys.time(), "%Y-%m-%d %H:%M:%S")
    )
  })
}

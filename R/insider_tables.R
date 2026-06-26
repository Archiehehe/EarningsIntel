insider_transactions_for_symbol <- function(symbol) {
  symbol <- normalize_tickers(symbol)
  if (!length(symbol)) {
    return(tibble::tibble(Ticker = character(), Insider = character(), Role = character(), Date = character(), Transaction = character(), Badge = character(), Shares = character(), Price = character(), Value = character(), `Filing Date` = character()))
  }
  rows <- read_store("insider_transactions") |> dplyr::filter(.data$symbol == !!symbol[[1]])
  insider_transactions_format(rows)
}

insider_transactions_table <- function(scope, period = 365, filter = "all") {
  symbols <- symbols_for_scope(scope)
  rows <- read_store("insider_transactions") |>
    dplyr::filter(.data$symbol %in% symbols) |>
    dplyr::mutate(date = as.Date(.data$transaction_date)) |>
    dplyr::filter(!is.na(.data$date), .data$date >= Sys.Date() - as.integer(period))
  if (filter == "buys") rows <- rows |> dplyr::filter(.data$is_buy == "TRUE")
  if (filter == "sells") rows <- rows |> dplyr::filter(.data$is_sell == "TRUE")
  if (filter == "open_market") rows <- rows |> dplyr::filter(.data$is_open_market == "TRUE")
  insider_transactions_format(rows)
}

insider_transactions_format <- function(rows, include_source = FALSE) {
  if (!nrow(rows)) {
    return(tibble::tibble(Ticker = character(), Insider = character(), Role = character(), Date = character(), Transaction = character(), Badge = character(), Shares = character(), Price = character(), Value = character(), `Filing Date` = character()))
  }
  rows |>
    dplyr::arrange(dplyr::desc(as.Date(.data$transaction_date))) |>
    dplyr::transmute(
      Ticker = vapply(.data$symbol, function(x) html_chr(ui_ticker_pill(x)), character(1)),
      Insider = ifelse(nzchar(.data$insider_name), .data$insider_name, dash()),
      Role = ifelse(nzchar(.data$role), .data$role, dash()),
      Date = vapply(.data$transaction_date, fmt_date, character(1)),
      Transaction = ifelse(nzchar(.data$transaction_label), .data$transaction_label, dash()),
      Badge = ifelse(nzchar(.data$badge), .data$badge, dash()),
      Shares = vapply(.data$shares, fmt_num, character(1)),
      Price = vapply(.data$price, fmt_money, character(1)),
      Value = vapply(.data$transaction_value, fmt_money, character(1)),
      `Filing Date` = vapply(.data$filing_date, fmt_date, character(1))
    )
}

insider_metrics_for_symbol <- function(symbol) {
  symbol <- normalize_tickers(symbol)
  if (!length(symbol)) {
    return(list(bought_3m = dash(), sold_3m = dash(), net_3m = dash(), net_12m = dash(), open_market_buys = dash(), open_market_sells = dash(), latest_filing = dash()))
  }
  row <- read_store("insider_summaries") |> dplyr::filter(.data$symbol == !!symbol[[1]])
  if (!nrow(row)) {
    return(list(bought_3m = dash(), sold_3m = dash(), net_3m = dash(), net_12m = dash(), open_market_buys = dash(), open_market_sells = dash(), latest_filing = dash()))
  }
  list(
    bought_3m = fmt_num(row$bought_3m[[1]], 0),
    sold_3m = fmt_num(row$sold_3m[[1]], 0),
    net_3m = fmt_num(row$net_3m[[1]], 0),
    net_12m = fmt_num(row$net_12m[[1]], 0),
    open_market_buys = fmt_num(row$open_market_buys[[1]], 0),
    open_market_sells = fmt_num(row$open_market_sells[[1]], 0),
    latest_filing = fmt_date(row$latest_filing[[1]])
  )
}

insider_summary_table <- function(symbol) {
  m <- insider_metrics_for_symbol(symbol)
  tibble::tibble(
    Metric = c("Shares Bought", "Shares Sold", "Net Shares", "Total Transactions", "Open-Market Buys", "Open-Market Sells"),
    `3M` = c(m$bought_3m, m$sold_3m, m$net_3m, dash(), m$open_market_buys, m$open_market_sells),
    `12M` = c(dash(), dash(), m$net_12m, dash(), dash(), dash())
  )
}

insider_scope_metrics <- function(scope, period = 90) {
  symbols <- symbols_for_scope(scope)
  rows <- read_store("insider_transactions") |>
    dplyr::filter(.data$symbol %in% symbols) |>
    dplyr::mutate(date = as.Date(.data$transaction_date), shares_num = as.numeric(.data$shares), value_num = as.numeric(.data$transaction_value)) |>
    dplyr::filter(!is.na(.data$date), .data$date >= Sys.Date() - as.integer(period))
  list(
    tracked_symbols = length(symbols),
    latest_filing = if (nrow(rows)) fmt_date(max(rows$filing_date, na.rm = TRUE)) else dash(),
    open_market_buys = sum(rows$is_buy == "TRUE" & rows$is_open_market == "TRUE", na.rm = TRUE),
    open_market_sells = sum(rows$is_sell == "TRUE" & rows$is_open_market == "TRUE", na.rm = TRUE),
    net_shares = fmt_num(sum(ifelse(rows$is_buy == "TRUE", rows$shares_num, -rows$shares_num), na.rm = TRUE), 0),
    total_value = fmt_money(sum(rows$value_num, na.rm = TRUE))
  )
}

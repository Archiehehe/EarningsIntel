get_ticker_detail <- function(symbol) {
  symbol <- normalize_tickers(symbol)
  if (!length(symbol)) {
    symbol <- ""
  } else {
    symbol <- symbol[[1]]
  }
  resolved <- resolve_company(symbol)
  exchange <- resolved$exchange %||% ""

  upcoming <- read_store("upcoming_earnings") |>
    dplyr::filter(.data$symbol == !!symbol) |>
    dplyr::mutate(date = as.Date(.data$event_date)) |>
    dplyr::filter(!is.na(.data$date), .data$date >= Sys.Date()) |>
    dplyr::arrange(.data$date) |>
    dplyr::slice_head(n = 1)

  settings <- read_settings()
  reported <- read_store("reported_earnings") |>
    dplyr::filter(.data$symbol == !!symbol) |>
    dplyr::mutate(date = as.Date(.data$report_date)) |>
    dplyr::filter(!is.na(.data$date)) |>
    dplyr::arrange(dplyr::desc(.data$date)) |>
    dplyr::slice_head(n = settings$ticker_history_quarters)

  company <- if (nzchar(resolved$company_name) && resolved$company_name != "Unresolved") resolved$company_name else ""
  if (!nzchar(company) && nrow(upcoming)) {
    hit <- upcoming$company_name[[1]] %||% ""
    if (nzchar(hit) && hit != "Unresolved") company <- hit
  }
  if (!nzchar(company) && nrow(reported)) {
    hit <- reported$company_name[[1]] %||% ""
    if (nzchar(hit) && hit != "Unresolved") company <- hit
  }
  if (!nzchar(company)) company <- symbol

  reactions <- read_store("reaction_windows") |> dplyr::filter(.data$symbol == !!symbol)
  insiders <- read_store("insider_transactions") |> dplyr::filter(.data$symbol == !!symbol)
  summary <- read_store("insider_summaries") |> dplyr::filter(.data$symbol == !!symbol)
  forecast <- read_store("analyst_forecasts") |> dplyr::filter(.data$symbol == !!symbol)

  latest_eps <- dash()
  if (nrow(reported)) {
    latest_label <- reported$beat_miss[[1]] %||% ""
    latest_eps <- ifelse(nzchar(latest_label), latest_label, fmt_num(reported$eps_actual[[1]]))
  }
  insider_metric <- dash()
  if (nrow(summary)) {
    insider_metric <- glue::glue("{fmt_num(summary$open_market_buys[[1]], 0)} buys / {fmt_num(summary$open_market_sells[[1]], 0)} sells")
  }
  consensus_pt <- dash()
  if (nrow(forecast) && nzchar(forecast$consensus[[1]])) {
    consensus_pt <- fmt_money(forecast$consensus[[1]])
  }

  forecast_metrics <- list(
    consensus_price = dash(),
    upside_pct = dash(),
    rating = dash()
  )
  if (nrow(forecast) && nzchar(forecast$consensus[[1]])) {
    forecast_metrics$consensus_price <- fmt_money(forecast$consensus[[1]])
    forecast_metrics$upside_pct <- if (nzchar(forecast$upside_pct[[1]])) html_chr(fmt_return(as.numeric(forecast$upside_pct[[1]]))) else dash()
    forecast_metrics$rating <- if (nzchar(forecast$rating[[1]])) forecast$rating[[1]] else dash()
  }

  list(
    symbol = symbol,
    company_name = company,
    exchange = exchange,
    metrics = list(
      valid_events = nrow(upcoming) + nrow(reported),
      upcoming = nrow(upcoming),
      reported = nrow(reported),
      insiders = insider_metric,
      consensus_pt = consensus_pt,
      latest_eps = latest_eps
    ),
    forecast_metrics = forecast_metrics,
    upcoming = ticker_upcoming_table(upcoming),
    reported = ticker_reported_table(reported, reactions),
    insiders = ticker_insider_table(insiders),
    forecast = ticker_forecast_table(forecast)
  )
}

ticker_upcoming_table <- function(rows) {
  if (!nrow(rows)) {
    return(tibble::tibble(Date = "No upcoming earnings date available from current free sources.", Estimate = dash()))
  }
  rows |>
    dplyr::transmute(
      Date = vapply(.data$event_date, fmt_date, character(1)),
      Estimate = vapply(.data$eps_estimate, fmt_num, character(1))
    )
}

ticker_reported_table <- function(reported, reactions) {
  if (!nrow(reported)) {
    return(tibble::tibble(Date = character(), Estimate = character(), Actual = character(), `Beat/Miss` = character(), `1D` = character(), `3D` = character(), `1W` = character()))
  }
  reported |>
    dplyr::left_join(reactions, by = c("symbol", "report_date")) |>
    dplyr::transmute(
      Date = vapply(.data$report_date, fmt_date, character(1)),
      Estimate = vapply(.data$eps_estimate, fmt_num, character(1)),
      Actual = vapply(.data$eps_actual, fmt_num, character(1)),
      `Beat/Miss` = ifelse(!is.na(.data$beat_miss) & nzchar(.data$beat_miss), .data$beat_miss, dash()),
      `1D` = vapply(.data$reaction_1d, function(x) html_chr(fmt_return(x)), character(1)),
      `3D` = vapply(.data$reaction_3d, function(x) html_chr(fmt_return(x)), character(1)),
      `1W` = vapply(.data$reaction_1w, function(x) html_chr(fmt_return(x)), character(1))
    )
}

ticker_forecast_table <- function(rows) {
  if (!nrow(rows) || all(!nzchar(rows$consensus))) {
    return(tibble::tibble(Consensus = dash(), High = dash(), Low = dash(), Median = dash(), `Current Price` = dash(), `Upside` = dash(), Rating = dash(), Analysts = dash()))
  }
  rows |>
    dplyr::transmute(
      Consensus = vapply(.data$consensus, fmt_money, character(1)),
      High = vapply(.data$high, fmt_money, character(1)),
      Low = vapply(.data$low, fmt_money, character(1)),
      Median = vapply(.data$median, fmt_money, character(1)),
      `Current Price` = vapply(.data$current_price, fmt_money, character(1)),
      `Upside` = vapply(.data$upside_pct, function(x) ifelse(nzchar(x) && !is.na(suppressWarnings(as.numeric(x))), html_chr(fmt_return(as.numeric(x))), dash()), character(1)),
      Rating = ifelse(nzchar(.data$rating), .data$rating, dash()),
      Analysts = ifelse(nzchar(.data$total_analysts), .data$total_analysts, dash())
    )
}

ticker_insider_table <- function(rows) {
  if (!nrow(rows)) {
    return(tibble::tibble())
  }
  rows |>
    dplyr::arrange(dplyr::desc(as.Date(.data$transaction_date))) |>
    dplyr::slice_head(n = 8) |>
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

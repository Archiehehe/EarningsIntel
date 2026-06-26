fetch_analyst_forecast <- function(symbol) {
  symbol <- normalize_tickers(symbol)
  if (!length(symbol)) return(empty_forecast_rows())
  symbol <- symbol[[1]]
  resolved <- resolve_company(symbol)
  fmp <- fetch_fmp_forecast(symbol, resolved$company_name)
  if (nrow(fmp) && any(nzchar(fmp$consensus %||% ""))) return(fmp)
  fetch_marketbeat_forecast(symbol, resolved$company_name, resolved$exchange %||% "")
}

fetch_fmp_forecast <- function(symbol, company_name) {
  api_key <- optional_key("FMP_API_KEY")
  if (!nzchar(api_key)) return(empty_forecast_rows())
  symbol <- normalize_tickers(symbol)
  if (!length(symbol)) return(empty_forecast_rows())
  sym <- symbol[[1]]
  url <- paste0("https://financialmodelingprep.com/stable/price-target?symbol=", utils::URLencode(sym, reserved = TRUE), "&apikey=", utils::URLencode(api_key, reserved = TRUE))
  payload <- optional_json_payload(url, "fmp", "forecast", 1)
  if (!length(payload)) return(empty_forecast_rows())
  row <- payload[[1]]
  consensus <- clean_provider_numeric(flexible_field_string(row, "priceTargetAvg", "priceTarget", "targetConsensus"))
  high <- clean_provider_numeric(flexible_field_string(row, "priceTargetHigh", "high"))
  low <- clean_provider_numeric(flexible_field_string(row, "priceTargetLow", "low"))
  median <- clean_provider_numeric(flexible_field_string(row, "priceTargetMedian", "median"))
  current_price <- clean_provider_numeric(flexible_field_string(row, "price", "currentPrice", "lastPrice"))
  num_analysts <- clean_provider_numeric(flexible_field_string(row, "numberOfAnalysts", "numberAnalysts", "numAnalysts"))
  if (is.na(consensus)) return(empty_forecast_rows())
  upside_pct <- if (!is.na(consensus) && !is.na(current_price) && current_price > 0) ((consensus - current_price) / current_price) * 100 else NA_real_
  tibble::tibble(
    symbol = sym,
    company_name = ifelse(nzchar(company_name), company_name, "Unresolved"),
    consensus = as.character(round(consensus, 2)),
    high = ifelse(is.na(high), "", as.character(round(high, 2))),
    low = ifelse(is.na(low), "", as.character(round(low, 2))),
    median = ifelse(is.na(median), "", as.character(round(median, 2))),
    current_price = ifelse(is.na(current_price), "", as.character(round(current_price, 2))),
    upside_pct = ifelse(is.na(upside_pct), "", as.character(round(upside_pct, 2))),
    rating = "",
    total_analysts = ifelse(is.na(num_analysts), "", as.character(round(num_analysts, 0))),
    source = "fmp",
    fetched_at = format(Sys.time(), "%Y-%m-%d %H:%M:%S")
  )
}

empty_forecast_rows <- function() {
  as.data.frame(setNames(rep(list(character()), length(store_schema("analyst_forecasts"))), store_schema("analyst_forecasts")))
}

marketbeat_exchange_segment <- function(symbol, exchange = "") {
  prefix <- tradingview_exchange_prefix(symbol, exchange)
  switch(prefix,
    "NYSE" = "NYSE",
    "AMEX" = "NYSEAMERICAN",
    "OTC" = "OTCMKTS",
    "NASDAQ"
  )
}

marketbeat_forecast_url <- function(symbol, exchange = "") {
  symbol <- normalize_tickers(symbol)
  if (!length(symbol)) return("")
  paste0("https://www.marketbeat.com/stocks/", marketbeat_exchange_segment(symbol[[1]], exchange), "/", symbol[[1]], "/forecast/")
}

fetch_marketbeat_forecast <- function(symbol, company_name = "", exchange = "") {
  symbol <- normalize_tickers(symbol)
  if (!length(symbol)) return(empty_forecast_rows())
  sym <- symbol[[1]]
  url <- marketbeat_forecast_url(sym, exchange)
  response <- safe_get(url, timeout = 8)
  if (!is_successful_response(response)) return(empty_forecast_rows())
  text <- clean_html_text(httr2::resp_body_string(response))
  consensus <- marketbeat_text_number(text, "average price target is \\$([0-9,.]+)")
  high <- marketbeat_text_number(text, "highest price target for [A-Z0-9.-]+ is \\$([0-9,.]+)")
  low <- marketbeat_text_number(text, "lowest price target for [A-Z0-9.-]+ is \\$([0-9,.]+)")
  current_price <- marketbeat_text_number(text, "current price of \\$([0-9,.]+)")
  upside_pct <- marketbeat_text_number(text, "forecasted upside of (-?[0-9,.]+)%")
  total_analysts <- marketbeat_text_number(text, "According to the ([0-9,.]+) analysts")
  rating <- marketbeat_text_value(text, "consensus rating of \"([^\"]+)\"")
  rating <- trimws(gsub("\\.$", "", rating))
  if (is.na(consensus)) return(empty_forecast_rows())
  if (is.na(upside_pct) && !is.na(current_price) && current_price > 0) {
    upside_pct <- ((consensus - current_price) / current_price) * 100
  }
  tibble::tibble(
    symbol = sym,
    company_name = ifelse(nzchar(company_name), company_name, company_name_for_symbol(sym)),
    consensus = as.character(round(consensus, 2)),
    high = ifelse(is.na(high), "", as.character(round(high, 2))),
    low = ifelse(is.na(low), "", as.character(round(low, 2))),
    median = "",
    current_price = ifelse(is.na(current_price), "", as.character(round(current_price, 2))),
    upside_pct = ifelse(is.na(upside_pct), "", as.character(round(upside_pct, 2))),
    rating = rating,
    total_analysts = ifelse(is.na(total_analysts), "", as.character(round(total_analysts, 0))),
    source = "marketbeat",
    fetched_at = format(Sys.time(), "%Y-%m-%d %H:%M:%S")
  )
}

marketbeat_text_number <- function(text, pattern) {
  value <- marketbeat_text_value(text, pattern)
  clean_provider_numeric(value)
}

marketbeat_text_value <- function(text, pattern) {
  hit <- regmatches(text, regexpr(pattern, text, ignore.case = TRUE, perl = TRUE))
  if (!length(hit) || !nzchar(hit)) return("")
  sub(pattern, "\\1", hit, ignore.case = TRUE, perl = TRUE)
}

refresh_forecast_symbols <- function(symbols) {
  symbols <- normalize_tickers(symbols)
  if (!length(symbols)) {
    return(list(status = "ok", title = "No symbols.", message = "Add symbols before fetching analyst forecasts."))
  }
  all_rows <- purrr::map_dfr(symbols, function(symbol) {
    result <- fetch_analyst_forecast(symbol)
    if (!nrow(result) || all(!nzchar(result$consensus))) {
      return(empty_forecast_rows())
    }
    result
  })
  if (nrow(all_rows)) {
    all_rows <- all_rows %>% dplyr::filter(nzchar(.data$symbol))
  }
  current <- read_store("analyst_forecasts")
  current <- current %>% dplyr::filter(!.data$symbol %in% all_rows$symbol)
  write_store("analyst_forecasts", dplyr::bind_rows(current, all_rows))
  msg <- glue::glue("{length(symbols)} symbols checked; {nrow(all_rows)} forecasts cached.")
  append_provider_run("analyst_forecast", "forecast", "manual", length(symbols), nrow(all_rows), nrow(all_rows), status = "ok", message = msg)
  list(status = "ok", title = "Analyst forecasts complete.", message = msg)
}

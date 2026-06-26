fetch_stooq_prices <- function(symbol, start = Sys.Date() - 180, end = Sys.Date()) {
  symbol <- normalize_tickers(symbol)
  if (!length(symbol)) {
    return(tibble::tibble())
  }
  base <- tolower(gsub("[./]", "-", symbol[[1]]))
  candidates <- unique(c(paste0(base, ".us"), base))
  rows <- tibble::tibble()
  for (stooq_symbol in candidates) {
    url <- paste0(
      "https://stooq.com/q/d/l/?s=", utils::URLencode(stooq_symbol, reserved = TRUE),
      "&d1=", format(as.Date(start), "%Y%m%d"),
      "&d2=", format(as.Date(end), "%Y%m%d"),
      "&i=d"
    )
    response <- safe_get(url, user_agent = "EarningsIntel open-source app", timeout = 5)
    if (!is_successful_response(response)) next
    csv <- httr2::resp_body_string(response)
    rows <- parse_stooq_price_csv(symbol[[1]], csv, start, end)
    if (nrow(rows)) return(rows)
  }
  tibble::tibble()
}

parse_stooq_price_csv <- function(symbol, csv, start = Sys.Date() - 180, end = Sys.Date()) {
  if (contains_provider_error(csv) || !grepl("^date", csv, ignore.case = TRUE)) return(tibble::tibble())
  rows <- tryCatch(readr::read_csv(I(csv), show_col_types = FALSE), error = function(e) tibble::tibble())
  if (!nrow(rows) || !"Close" %in% names(rows) || !"Date" %in% names(rows)) return(tibble::tibble())
  tibble::tibble(
    symbol = symbol,
    date = as.character(as.Date(rows$Date)),
    close = as.character(rows$Close),
    source_provider = "stooq",
    fetched_at = format(Sys.time(), "%Y-%m-%d %H:%M:%S")
  ) |>
    dplyr::filter(!is.na(as.Date(.data$date)), as.Date(.data$date) >= as.Date(start), as.Date(.data$date) <= as.Date(end))
}

fetch_stooq_prices_many <- function(symbols, start = Sys.Date() - 180, end = Sys.Date()) {
  symbols <- normalize_tickers(symbols)
  if (!length(symbols)) return(tibble::tibble())
  attempt_fetch <- function(candidate_symbols, original_symbols) {
    urls <- stats::setNames(
      paste0(
        "https://stooq.com/q/d/l/?s=", utils::URLencode(candidate_symbols, reserved = TRUE),
        "&d1=", format(as.Date(start), "%Y%m%d"),
        "&d2=", format(as.Date(end), "%Y%m%d"),
        "&i=d"
      ),
      original_symbols
    )
    responses <- fetch_urls_parallel(urls, user_agent = "EarningsIntel open-source app", timeout = 5, max_active = 12)
    purrr::map_dfr(original_symbols, function(sym) {
      resp <- responses[[sym]] %||% NULL
      if (!is_successful_response(resp)) return(tibble::tibble())
      parse_stooq_price_csv(sym, httr2::resp_body_string(resp), start, end)
    })
  }

  base <- tolower(gsub("[./]", "-", symbols))
  first_rows <- attempt_fetch(paste0(base, ".us"), symbols)
  missing <- setdiff(symbols, unique(first_rows$symbol %||% character()))
  if (!length(missing)) return(first_rows)
  missing_base <- tolower(gsub("[./]", "-", missing))
  dplyr::bind_rows(first_rows, attempt_fetch(missing_base, missing))
}

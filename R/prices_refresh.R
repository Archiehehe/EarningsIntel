refresh_prices_for_symbol <- function(symbol, around_date = Sys.Date()) {
  start <- as.Date(around_date) - 10
  end <- as.Date(around_date) + 10
  rows <- fetch_yahoo_prices(symbol, start, end)
  if (!nrow(rows)) {
    rows <- dplyr::bind_rows(
      fetch_twelve_prices(symbol, start, end),
      fetch_stooq_prices(symbol, start, end)
    )
  }
  if (!nrow(rows) || !all(c("symbol", "date") %in% names(rows))) {
    return(invisible(FALSE))
  }
  rows <- rows |>
    dplyr::group_by(.data$symbol, .data$date) |>
    dplyr::slice_head(n = 1) |>
    dplyr::ungroup()
  existing <- read_store("prices_cache")
  existing <- existing[!(existing$symbol %in% rows$symbol & existing$date %in% rows$date), , drop = FALSE]
  write_store("prices_cache", dplyr::bind_rows(existing, rows))
  invisible(TRUE)
}

refresh_prices_for_symbol_range <- function(symbol, start, end) {
  rows <- fetch_yahoo_prices(symbol, start, end)
  if (!nrow(rows)) {
    rows <- dplyr::bind_rows(
      fetch_twelve_prices(symbol, start, end),
      fetch_stooq_prices(symbol, start, end)
    )
  }
  if (!nrow(rows) || !all(c("symbol", "date") %in% names(rows))) return(FALSE)
  rows <- rows |>
    dplyr::group_by(.data$symbol, .data$date) |>
    dplyr::slice_head(n = 1) |>
    dplyr::ungroup()
  existing <- read_store("prices_cache")
  existing <- existing[!(existing$symbol %in% rows$symbol & existing$date %in% rows$date), , drop = FALSE]
  write_store("prices_cache", dplyr::bind_rows(existing, rows))
  TRUE
}

fetch_twelve_prices <- function(symbol, start = Sys.Date() - 180, end = Sys.Date()) {
  api_key <- optional_key("TWELVE_DATA_API_KEY")
  symbol <- normalize_tickers(symbol)
  if (!length(symbol) || !nzchar(api_key)) return(tibble::tibble())
  outputsize <- max(30, as.integer(as.Date(end) - as.Date(start)) + 20)
  url <- paste0(
    "https://api.twelvedata.com/time_series?symbol=", utils::URLencode(symbol[[1]], reserved = TRUE),
    "&interval=1day&outputsize=", outputsize,
    "&apikey=", utils::URLencode(api_key, reserved = TRUE)
  )
  payload <- optional_json_payload(url, "twelve_data", "prices", 1)
  parse_twelve_price_payload(symbol[[1]], payload, start, end)
}

parse_twelve_price_payload <- function(symbol, payload, start = Sys.Date() - 180, end = Sys.Date()) {
  values <- payload$values %||% list()
  if (!length(values)) return(tibble::tibble())
  if (is.data.frame(values)) values <- split(values, seq_len(nrow(values)))
  purrr::map_dfr(values, function(row) {
    date <- parse_provider_date(flexible_field_string(row, "datetime", "date"))
    close <- clean_provider_numeric(flexible_field_string(row, "close"))
    if (is.na(date) || is.na(close) || date < as.Date(start) || date > as.Date(end)) return(tibble::tibble())
    tibble::tibble(
      symbol = symbol[[1]],
      date = as.character(date),
      close = as.character(close),
      source_provider = "twelve_data",
      fetched_at = format(Sys.time(), "%Y-%m-%d %H:%M:%S")
    )
  })
}

fetch_twelve_prices_many <- function(symbols, start = Sys.Date() - 180, end = Sys.Date()) {
  api_key <- optional_key("TWELVE_DATA_API_KEY")
  symbols <- normalize_tickers(symbols)
  if (!length(symbols) || !nzchar(api_key)) return(tibble::tibble())
  outputsize <- max(30, as.integer(as.Date(end) - as.Date(start)) + 20)
  urls <- stats::setNames(
    paste0(
      "https://api.twelvedata.com/time_series?symbol=", utils::URLencode(symbols, reserved = TRUE),
      "&interval=1day&outputsize=", outputsize,
      "&apikey=", utils::URLencode(api_key, reserved = TRUE)
    ),
    symbols
  )
  responses <- fetch_urls_parallel(urls, timeout = 5, max_active = 10)
  purrr::map_dfr(symbols, function(sym) {
    response <- responses[[sym]] %||% NULL
    if (!is_successful_response(response)) return(tibble::tibble())
    body <- httr2::resp_body_string(response)
    if (contains_provider_error(body)) return(tibble::tibble())
    payload <- tryCatch(jsonlite::fromJSON(body, simplifyVector = FALSE), error = function(e) list())
    parse_twelve_price_payload(sym, payload, start, end)
  })
}

fetch_prices_parallel <- function(symbols, start, end) {
  symbols <- normalize_tickers(symbols)
  if (!length(symbols)) return(tibble::tibble())
  needs_fetch <- character()
  existing <- read_store("prices_cache")
  for (sym in symbols) {
    sym_rows <- existing[existing$symbol == sym, , drop = FALSE]
    if (!nrow(sym_rows)) {
      needs_fetch <- c(needs_fetch, sym)
      next
    }
    sym_dates <- as.Date(sym_rows$date)
    if (length(sym_dates) == 0 ||
        max(sym_dates, na.rm = TRUE) < as.Date(end) - 1 ||
        min(sym_dates, na.rm = TRUE) > as.Date(start) + 1) {
      needs_fetch <- c(needs_fetch, sym)
    }
  }
  if (!length(needs_fetch)) return(existing[existing$symbol %in% symbols, , drop = FALSE])
  new_rows <- fetch_yahoo_prices_many(needs_fetch, start, end)
  missing_after_yahoo <- setdiff(needs_fetch, unique(new_rows$symbol %||% character()))
  if (length(missing_after_yahoo)) {
    twelve_rows <- fetch_twelve_prices_many(missing_after_yahoo, start, end)
    if (nrow(twelve_rows)) {
      new_rows <- dplyr::bind_rows(new_rows, twelve_rows)
    }
  }
  missing_after_twelve <- setdiff(needs_fetch, unique(new_rows$symbol %||% character()))
  if (length(missing_after_twelve)) {
    stooq_rows <- fetch_stooq_prices_many(missing_after_twelve, start, end)
    if (nrow(stooq_rows)) {
      new_rows <- dplyr::bind_rows(new_rows, stooq_rows)
    }
  }
  if (nrow(new_rows)) {
    new_rows <- new_rows |> dplyr::group_by(.data$symbol, .data$date) |> dplyr::slice_head(n = 1) |> dplyr::ungroup()
    existing <- read_store("prices_cache")
    existing <- existing[!(existing$symbol %in% new_rows$symbol & existing$date %in% new_rows$date), , drop = FALSE]
    write_store("prices_cache", dplyr::bind_rows(existing, new_rows))
  }
  read_store("prices_cache") |> dplyr::filter(.data$symbol %in% symbols)
}

refresh_reactions_for_symbols <- function(symbols, max_events_per_symbol = NULL) {
  symbols <- normalize_tickers(symbols)
  reported <- read_store("reported_earnings") |>
    dplyr::filter(.data$symbol %in% symbols) |>
    dplyr::mutate(date = as.Date(.data$report_date)) |>
    dplyr::filter(!is.na(.data$date)) |>
    dplyr::arrange(.data$symbol, dplyr::desc(.data$date))
  if (!is.null(max_events_per_symbol)) {
    limit <- suppressWarnings(as.integer(max_events_per_symbol))
    if (!is.na(limit) && limit > 0L) {
      reported <- reported |>
        dplyr::group_by(.data$symbol) |>
        dplyr::slice_head(n = limit) |>
        dplyr::ungroup()
    }
  }
  if (!nrow(reported)) return(0L)
  date_ranges <- reported |>
    dplyr::group_by(.data$symbol) |>
    dplyr::summarise(
      min_date = min(.data$date, na.rm = TRUE),
      max_date = max(.data$date, na.rm = TRUE),
      .groups = "drop"
    )
  fetch_prices_parallel(
    date_ranges$symbol,
    min(date_ranges$min_date, na.rm = TRUE) - 10,
    max(date_ranges$max_date, na.rm = TRUE) + 14
  )
  reaction_rows <- purrr::map_dfr(seq_len(nrow(reported)), function(i) {
    calculate_reaction_windows(reported$symbol[[i]], reported$report_date[[i]])
  })
  current <- read_store("reaction_windows") |>
    dplyr::filter(!(.data$symbol %in% reaction_rows$symbol & .data$report_date %in% reaction_rows$report_date))
  write_store("reaction_windows", dplyr::bind_rows(current, reaction_rows))
  nrow(reaction_rows)
}

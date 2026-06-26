refresh_earnings_scope <- function(scope, progress_fn = NULL) {
  symbols <- tracked_symbols(scope)
  refresh_earnings_symbols(symbols, scope, progress_fn = progress_fn)
}

refresh_earnings_symbols <- function(symbols, scope = "manual", progress_fn = NULL) {
  symbols <- normalize_tickers(symbols)
  if (!length(symbols)) {
    append_provider_run("refresh", "earnings", scope, 0, status = "ok", message = "No symbols to refresh.")
    return(list(status = "ok", title = "No symbols.", message = "Add symbols before refreshing earnings."))
  }

  if (is.function(progress_fn)) progress_fn(0.1, "Preflight: resolving metadata")
  # Stage 1: Preflight - warm the in-memory company name cache
  metadata_for_symbols(symbols)

  cached_upcoming <- read_store("upcoming_earnings") |>
    dplyr::filter(.data$symbol %in% symbols)

  nasdaq_symbols <- symbols_without_future(symbols, cached_upcoming)
  if (is.function(progress_fn)) progress_fn(0.2, glue::glue("Checking Nasdaq calendar for {length(nasdaq_symbols)} symbols"))
  # Stage 2: Upcoming earnings. The no-key Nasdaq calendar is the fastest
  # broad sweep; optional APIs and public pages fill only remaining gaps.
  nasdaq_rows <- fetch_nasdaq_upcoming(
    nasdaq_symbols,
    allow_symbol_pages = scope %in% c("research", "single", "ticker") || length(nasdaq_symbols) <= 12L
  )

  api_symbols <- symbols_without_future(symbols, dplyr::bind_rows(cached_upcoming, nasdaq_rows))
  if (is.function(progress_fn)) progress_fn(0.34, glue::glue("Fetching optional calendars for {length(api_symbols)} missing symbols"))
  api_rows <- fetch_optional_api_upcoming(api_symbols)

  marketwatch_rows <- empty_upcoming_rows()
  missing_marketwatch <- symbols_without_future(symbols, dplyr::bind_rows(cached_upcoming, nasdaq_rows, api_rows))
  if (length(missing_marketwatch)) {
    if (is.function(progress_fn)) progress_fn(0.42, glue::glue("Checking public pages for {length(missing_marketwatch)} missing symbols"))
    marketwatch_rows <- fetch_marketwatch_upcoming(missing_marketwatch)
  }

  provider_rows <- dplyr::bind_rows(api_rows, marketwatch_rows, nasdaq_rows)

  if (is.function(progress_fn)) progress_fn(0.5, "Merging and projecting calendar")
  # Stage 3: Merge upcoming + project for gaps
  upcoming_candidates <- dplyr::bind_rows(cached_upcoming, provider_rows)

  projections <- purrr::map_dfr(symbols, function(symbol) {
    has_future <- nrow(upcoming_candidates |> dplyr::filter(.data$symbol == symbol, !is.na(as.Date(.data$event_date)), as.Date(.data$event_date) >= Sys.Date())) > 0
    if (has_future) empty_upcoming_rows() else project_next_earning(symbol)
  })

  merged_upcoming <- merge_earnings_events(dplyr::bind_rows(upcoming_candidates, projections))
  other_upcoming <- read_store("upcoming_earnings") |>
    dplyr::filter(!.data$symbol %in% symbols)
  write_store("upcoming_earnings", dplyr::bind_rows(other_upcoming, merged_upcoming))

  detail_symbols <- symbols

  if (is.function(progress_fn)) progress_fn(0.65, glue::glue("Fetching recent reported earnings for {length(detail_symbols)} symbols"))
  # Stage 4: Reported earnings - public Nasdaq calendar/API providers first,
  # then SEC only for a small set still missing any reported history.
  cached_reported <- read_store("reported_earnings") |>
    dplyr::filter(.data$symbol %in% detail_symbols)
  reported_nasdaq <- fetch_nasdaq_reported_calendar_api(detail_symbols)
  optional_reported_symbols <- optional_reported_symbols_for_refresh(
    detail_symbols,
    dplyr::bind_rows(cached_reported, reported_nasdaq),
    scope
  )
  reported_api <- dplyr::bind_rows(
    reported_nasdaq,
    fetch_optional_api_reported(optional_reported_symbols)
  )
  still_missing <- symbols_without_reported(detail_symbols, dplyr::bind_rows(cached_reported, reported_api))
  sec_limit <- suppressWarnings(as.integer(Sys.getenv("EI_SEC_REPORTED_LIMIT", "6")))
  if (is.na(sec_limit) || sec_limit < 0L) sec_limit <- 6L
  if (length(detail_symbols) <= 2L) sec_limit <- length(detail_symbols)
  sec_symbols <- still_missing[seq_len(min(length(still_missing), sec_limit))]
  reported_sec <- if (length(sec_symbols)) fetch_sec_reported(sec_symbols) else empty_reported_rows()
  reported_provider_rows <- dplyr::bind_rows(reported_api, reported_sec)
  merged_reported <- merge_reported_events(dplyr::bind_rows(cached_reported, reported_provider_rows))
  other_reported <- read_store("reported_earnings") |>
    dplyr::filter(!.data$symbol %in% detail_symbols)
  write_store("reported_earnings", dplyr::bind_rows(other_reported, merged_reported))

  missing_after_reported <- symbols_without_future(
    symbols,
    read_store("upcoming_earnings") |> dplyr::filter(.data$symbol %in% symbols)
  )
  late_projections <- purrr::map_dfr(missing_after_reported, project_next_earning)
  if (nrow(late_projections)) {
    current_upcoming <- read_store("upcoming_earnings") |>
      dplyr::filter(.data$symbol %in% symbols)
    merged_upcoming <- merge_earnings_events(dplyr::bind_rows(current_upcoming, late_projections))
    other_upcoming <- read_store("upcoming_earnings") |>
      dplyr::filter(!.data$symbol %in% symbols)
    write_store("upcoming_earnings", dplyr::bind_rows(other_upcoming, merged_upcoming))
  }

  if (is.function(progress_fn)) progress_fn(0.85, "Calculating price reactions")
  # Stage 5: Reactions (price fetch + calc)
  reaction_rows <- refresh_reactions_for_symbols(detail_symbols, max_events_per_symbol = 1L)

  append_provider_run(
    "refresh",
    "earnings",
    scope,
    length(symbols),
    nrow(provider_rows) + nrow(reported_provider_rows),
    nrow(merged_upcoming) + nrow(merged_reported) + reaction_rows,
    0,
    status = "ok",
    message = "Refresh completed using cache, public parsers, API providers, projections, and price reactions."
  )

  unavailable <- length(symbols) - length(unique(merged_upcoming$symbol))
  message <- glue::glue("{length(symbols)} symbols checked for upcoming events; {length(detail_symbols)} symbols checked for recent reported earnings/reactions; {nrow(merged_upcoming)} upcoming rows, {nrow(merged_reported)} reported rows, and {reaction_rows} reaction rows available.")
  if (unavailable > 0) {
    message <- paste0(message, " ", unavailable, " symbol(s) still need more source coverage.")
  }

  if (is.function(progress_fn)) progress_fn(1.0, "Completed refresh")
  list(
    status = "ok",
    title = "Earnings refresh complete.",
    message = message
  )
}

symbols_without_future <- function(symbols, rows) {
  symbols <- normalize_tickers(symbols)
  if (!length(symbols)) {
    return(character())
  }
  if (!nrow(rows) || !"symbol" %in% names(rows) || !"event_date" %in% names(rows)) {
    return(symbols)
  }
  future_symbols <- rows |>
    dplyr::mutate(parsed_date = as.Date(.data$event_date)) |>
    dplyr::filter(.data$symbol %in% symbols, !is.na(.data$parsed_date), .data$parsed_date >= Sys.Date()) |>
    dplyr::pull(.data$symbol) |>
    unique()
  setdiff(symbols, future_symbols)
}

symbols_without_reported <- function(symbols, rows) {
  symbols <- normalize_tickers(symbols)
  if (!length(symbols)) return(character())
  if (!nrow(rows) || !"symbol" %in% names(rows) || !"report_date" %in% names(rows)) {
    return(symbols)
  }
  reported_symbols <- rows |>
    dplyr::mutate(parsed_date = as.Date(.data$report_date)) |>
    dplyr::filter(.data$symbol %in% symbols, !is.na(.data$parsed_date), .data$parsed_date <= Sys.Date()) |>
    dplyr::pull(.data$symbol) |>
    unique()
  setdiff(symbols, reported_symbols)
}

optional_reported_symbols_for_refresh <- function(symbols, rows, scope = "manual") {
  symbols <- normalize_tickers(symbols)
  if (!length(symbols)) return(character())
  if (scope %in% c("research", "single", "ticker") || length(symbols) <= 2L) {
    return(symbols)
  }
  missing <- symbols_without_reported(symbols, rows)
  limit <- suppressWarnings(as.integer(Sys.getenv("EI_OPTIONAL_REPORTED_LIMIT", "10")))
  if (is.na(limit) || limit < 0L) limit <- 10L
  missing[seq_len(min(length(missing), limit))]
}

build_upcoming_urls <- function(providers) {
  from <- Sys.Date()
  to <- Sys.Date() + read_settings()$calendar_upcoming_days
  urls <- list()
  for (p in providers) {
    urls[[p]] <- switch(p,
      finnhub = paste0(
        "https://finnhub.io/api/v1/calendar/earnings?from=", format(from, "%Y-%m-%d"),
        "&to=", format(to, "%Y-%m-%d"),
        "&token=", utils::URLencode(optional_key("FINNHUB_API_KEY"), reserved = TRUE)
      ),
      fmp = paste0(
        "https://financialmodelingprep.com/stable/earnings-calendar?apikey=",
        utils::URLencode(optional_key("FMP_API_KEY"), reserved = TRUE),
        "&from=", format(from, "%Y-%m-%d"),
        "&to=", format(to, "%Y-%m-%d")
      ),
      alpha = paste0(
        "https://www.alphavantage.co/query?function=EARNINGS_CALENDAR&horizon=3month&apikey=",
        utils::URLencode(optional_key("ALPHA_VANTAGE_API_KEY"), reserved = TRUE)
      ),
      stop("unknown upcoming provider: ", p)
    )
  }
  urls
}

parse_upcoming_responses <- function(responses, providers, symbols) {
  dplyr::bind_rows(lapply(providers, function(p) {
    resp <- responses[[p]]
    if (!is_successful_response(resp)) return(empty_upcoming_rows())
    body <- httr2::resp_body_string(resp)
    if (contains_provider_error(body)) return(empty_upcoming_rows())
    switch(p,
      finnhub = parse_finnhub_upcoming(body, symbols),
      fmp = parse_fmp_upcoming(body, symbols),
      alpha = parse_alpha_upcoming(body, symbols),
      empty_upcoming_rows()
    )
  }))
}

parse_finnhub_upcoming <- function(body, symbols) {
  payload <- tryCatch(jsonlite::fromJSON(body, simplifyVector = FALSE), error = function(e) list())
  rows <- payload$earningsCalendar %||% list()
  if (!length(rows)) return(empty_upcoming_rows())
  if (is.data.frame(rows)) rows <- split(rows, seq_len(nrow(rows)))
  purrr::map_dfr(rows, function(row) {
    symbol <- toupper(trimws(flexible_field_string(row, "symbol", "ticker")))
    if (!symbol %in% symbols) return(empty_upcoming_rows())
    date <- parse_provider_date(flexible_field_string(row, "date", "reportDate"))
    if (is.na(date)) return(empty_upcoming_rows())
    eps <- clean_provider_numeric(flexible_field_string(row, "epsEstimate", "eps_estimate"))
    tibble::tibble(
      symbol = symbol,
      company_name = company_name_for_symbol(symbol),
      event_date = as.character(date),
      eps_estimate = ifelse(is.na(eps), "", as.character(eps)),
      event_status = "ESTIMATED",
      confidence_status = "MEDIUM",
      source_provider = "finnhub_calendar",
      source_url = "https://finnhub.io/docs/api/earnings-calendar",
      notes = "Estimated from Finnhub earnings calendar.",
      fetched_at = format(Sys.time(), "%Y-%m-%d %H:%M:%S"),
      source_conflict = "FALSE"
    )
  })
}

parse_fmp_upcoming <- function(body, symbols) {
  rows <- tryCatch(jsonlite::fromJSON(body, simplifyVector = FALSE), error = function(e) NULL)
  if (is.null(rows) || !length(rows)) return(empty_upcoming_rows())
  purrr::map_dfr(rows, function(row) {
    symbol <- toupper(trimws(flexible_field_string(row, "symbol", "ticker")))
    if (!symbol %in% symbols) return(empty_upcoming_rows())
    date <- parse_provider_date(flexible_field_string(row, "date", "reportDate"))
    if (is.na(date)) return(empty_upcoming_rows())
    eps <- clean_provider_numeric(flexible_field_string(row, "epsEstimated", "eps_estimated", "estimatedEPS", "epsEstimate"))
    tibble::tibble(
      symbol = symbol,
      company_name = company_name_for_symbol(symbol),
      event_date = as.character(date),
      eps_estimate = ifelse(is.na(eps), "", as.character(eps)),
      event_status = "ESTIMATED",
      confidence_status = "MEDIUM",
      source_provider = "fmp_calendar",
      source_url = "https://financialmodelingprep.com/developer/docs/stable/earnings-calendar",
      notes = "Estimated from FMP earnings calendar.",
      fetched_at = format(Sys.time(), "%Y-%m-%d %H:%M:%S"),
      source_conflict = "FALSE"
    )
  })
}

parse_alpha_upcoming <- function(body, symbols) {
  rows <- tryCatch(readr::read_csv(I(body), show_col_types = FALSE), error = function(e) tibble::tibble())
  if (!nrow(rows)) return(empty_upcoming_rows())
  names(rows) <- tolower(gsub("[^a-zA-Z0-9]+", "_", names(rows)))
  symbol_col <- names(rows)[names(rows) %in% c("symbol", "ticker")][1]
  date_col <- names(rows)[names(rows) %in% c("reportdate", "report_date", "date")][1]
  eps_col <- names(rows)[names(rows) %in% c("estimate", "epsestimate", "eps_estimate")][1]
  if (is.na(symbol_col) || is.na(date_col)) return(empty_upcoming_rows())
  out <- tibble::tibble(
    symbol = toupper(trimws(as.character(rows[[symbol_col]]))),
    company_name = "Unresolved",
    event_date = as.character(vapply(rows[[date_col]], function(x) as.character(parse_provider_date(x)), character(1))),
    eps_estimate = if (!is.na(eps_col)) as.character(vapply(rows[[eps_col]], clean_provider_numeric, numeric(1))) else "",
    event_status = "ESTIMATED",
    confidence_status = "MEDIUM",
    source_provider = "alpha_vantage_calendar",
    source_url = "https://www.alphavantage.co/documentation/#earnings-calendar",
    notes = "Estimated from Alpha Vantage earnings calendar.",
    fetched_at = format(Sys.time(), "%Y-%m-%d %H:%M:%S"),
    source_conflict = "FALSE"
  ) |>
    dplyr::filter(.data$symbol %in% symbols, !is.na(as.Date(.data$event_date)))
  hydrate_upcoming_companies(out)
}

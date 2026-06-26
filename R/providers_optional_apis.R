fetch_optional_api_upcoming <- function(symbols) {
  symbols <- normalize_tickers(symbols)
  if (!length(symbols)) {
    return(empty_upcoming_rows())
  }
  providers <- character()
  if (nzchar(optional_key("FINNHUB_API_KEY"))) providers <- c(providers, "finnhub")
  if (nzchar(optional_key("FMP_API_KEY"))) providers <- c(providers, "fmp")
  if (nzchar(optional_key("ALPHA_VANTAGE_API_KEY"))) providers <- c(providers, "alpha")
  if (!length(providers)) {
    return(empty_upcoming_rows())
  }
  responses <- fetch_urls_parallel(build_upcoming_urls(providers), timeout = 8, max_active = 5)
  parse_upcoming_responses(responses, providers, symbols)
}

fetch_optional_api_reported <- function(symbols) {
  symbols <- normalize_tickers(symbols)
  if (!length(symbols)) {
    return(empty_reported_rows())
  }
  fmp_rows <- fetch_fmp_reported(symbols)
  earningsapi_rows <- fetch_earningsapi_reported(symbols)
  twelve_rows <- fetch_twelve_reported(symbols)
  alpha_limit <- suppressWarnings(as.integer(Sys.getenv("ALPHA_REPORTED_LIMIT", "12")))
  if (is.na(alpha_limit) || alpha_limit < 0L) alpha_limit <- 12L
  covered <- unique(c(
    fmp_rows$symbol[nzchar(fmp_rows$symbol %||% "")],
    earningsapi_rows$symbol[nzchar(earningsapi_rows$symbol %||% "")],
    twelve_rows$symbol[nzchar(twelve_rows$symbol %||% "")]
  ))
  alpha_symbols <- setdiff(symbols, covered)
  alpha_symbols <- alpha_symbols[seq_len(min(length(alpha_symbols), alpha_limit))]
  dplyr::bind_rows(
    fmp_rows,
    earningsapi_rows,
    twelve_rows,
    fetch_alpha_reported(alpha_symbols)
  )
}

fetch_alpha_upcoming <- function(symbols) {
  api_key <- optional_key("ALPHA_VANTAGE_API_KEY")
  if (!nzchar(api_key)) return(empty_upcoming_rows())
  url <- paste0(
    "https://www.alphavantage.co/query?function=EARNINGS_CALENDAR&horizon=3month&apikey=",
    utils::URLencode(api_key, reserved = TRUE)
  )
  response <- safe_get(url, user_agent = "EarningsIntel open-source Shiny app", timeout = 8)
  if (!is_successful_response(response)) {
    append_provider_run("alpha_vantage", "upcoming", "all", length(symbols), status = "provider_unavailable", message = "Alpha Vantage calendar unavailable.")
    return(empty_upcoming_rows())
  }
  body <- httr2::resp_body_string(response)
  if (contains_provider_error(body)) {
    append_provider_run("alpha_vantage", "upcoming", "all", length(symbols), status = "provider_limited", message = "Alpha Vantage calendar response was not usable.")
    return(empty_upcoming_rows())
  }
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

fetch_fmp_upcoming <- function(symbols) {
  api_key <- optional_key("FMP_API_KEY")
  if (!nzchar(api_key)) return(empty_upcoming_rows())
  from <- Sys.Date()
  to <- Sys.Date() + read_settings()$calendar_upcoming_days
  url <- paste0(
    "https://financialmodelingprep.com/stable/earnings-calendar?apikey=", utils::URLencode(api_key, reserved = TRUE),
    "&from=", format(from, "%Y-%m-%d"),
    "&to=", format(to, "%Y-%m-%d")
  )
  rows <- optional_json_request(url, "fmp", "upcoming", length(symbols))
  if (is.null(rows)) return(empty_upcoming_rows())
  parsed <- purrr::map_dfr(rows, function(row) {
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
  parsed
}

fetch_finnhub_upcoming <- function(symbols) {
  api_key <- optional_key("FINNHUB_API_KEY")
  if (!nzchar(api_key)) return(empty_upcoming_rows())
  from <- Sys.Date()
  to <- Sys.Date() + read_settings()$calendar_upcoming_days
  url <- paste0(
    "https://finnhub.io/api/v1/calendar/earnings?from=", format(from, "%Y-%m-%d"),
    "&to=", format(to, "%Y-%m-%d"),
    "&token=", utils::URLencode(api_key, reserved = TRUE)
  )
  payload <- optional_json_payload(url, "finnhub", "upcoming", length(symbols))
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

fetch_alpha_reported <- function(symbols) {
  api_key <- optional_key("ALPHA_VANTAGE_API_KEY")
  symbols <- normalize_tickers(symbols)
  if (!nzchar(api_key) || !length(symbols)) return(empty_reported_rows())
  urls <- stats::setNames(
    paste0(
      "https://www.alphavantage.co/query?function=EARNINGS&symbol=", utils::URLencode(symbols, reserved = TRUE),
      "&apikey=", utils::URLencode(api_key, reserved = TRUE)
    ),
    symbols
  )
  responses <- fetch_urls_parallel(urls, user_agent = "EarningsIntel open-source Shiny app", timeout = 8, max_active = 6)
  purrr::map_dfr(symbols, function(symbol) {
    response <- responses[[symbol]] %||% NULL
    if (!is_successful_response(response)) return(empty_reported_rows())
    body <- httr2::resp_body_string(response)
    if (contains_provider_error(body)) return(empty_reported_rows())
    payload <- tryCatch(jsonlite::fromJSON(body, simplifyVector = FALSE), error = function(e) list())
    rows <- payload$quarterlyEarnings %||% list()
    if (!length(rows)) return(empty_reported_rows())
    if (is.data.frame(rows)) rows <- split(rows, seq_len(nrow(rows)))
    purrr::map_dfr(head(rows, 12), function(row) reported_row_from_fields(
      symbol = symbol,
      company = company_name_for_symbol(symbol),
      report_date = flexible_field_string(row, "reportedDate", "reportDate", "date"),
      estimate = flexible_field_string(row, "estimatedEPS", "epsEstimate", "estimate"),
      actual = flexible_field_string(row, "reportedEPS", "epsActual", "actual"),
      provider = "alpha_vantage_earnings",
      source_url = "https://www.alphavantage.co/documentation/#earnings"
    ))
  })
}

fetch_fmp_reported <- function(symbols) {
  api_key <- optional_key("FMP_API_KEY")
  if (!nzchar(api_key) || !length(symbols)) return(empty_reported_rows())
  symbols <- normalize_tickers(symbols)
  if (!length(symbols)) return(empty_reported_rows())

  urls <- paste0(
    "https://financialmodelingprep.com/stable/earnings?symbol=",
    utils::URLencode(symbols, reserved = TRUE),
    "&apikey=", utils::URLencode(api_key, reserved = TRUE)
  )

  responses <- fetch_urls_parallel(urls, timeout = 8, max_active = 10)

  dplyr::bind_rows(lapply(seq_along(symbols), function(i) {
    sym <- symbols[[i]]
    resp <- responses[[i]]
    if (!is_successful_response(resp)) return(empty_reported_rows())
    body <- httr2::resp_body_string(resp)
    if (contains_provider_error(body)) return(empty_reported_rows())
    rows <- tryCatch(jsonlite::fromJSON(body, simplifyVector = FALSE), error = function(e) NULL)
    if (is.null(rows) || !length(rows)) return(empty_reported_rows())
    purrr::map_dfr(head(rows, 12), function(row) reported_row_from_fields(
      symbol = sym,
      company = company_name_for_symbol(sym),
      report_date = flexible_field_string(row, "date", "reportDate"),
      estimate = flexible_field_string(row, "epsEstimated", "eps_estimated", "estimatedEPS", "epsEstimate"),
      actual = flexible_field_string(row, "eps", "epsActual", "actualEPS", "reportedEPS"),
      provider = "fmp_earnings",
      source_url = "https://financialmodelingprep.com/developer/docs/stable/earnings"
    ))
  }))
}

fetch_earningsapi_reported <- function(symbols) {
  api_key <- optional_key("EARNINGS_API_KEY")
  symbols <- normalize_tickers(symbols)
  if (!nzchar(api_key) || !length(symbols)) return(empty_reported_rows())
  urls <- stats::setNames(
    paste0("https://api.earningsapi.com/v1/earnings?symbol=", utils::URLencode(symbols, reserved = TRUE), "&apikey=", utils::URLencode(api_key, reserved = TRUE)),
    symbols
  )
  responses <- fetch_urls_parallel(urls, timeout = 8, max_active = 10)
  purrr::map_dfr(symbols, function(symbol) {
    response <- responses[[symbol]] %||% NULL
    if (!is_successful_response(response)) return(empty_reported_rows())
    body <- httr2::resp_body_string(response)
    if (contains_provider_error(body)) return(empty_reported_rows())
    payload <- tryCatch(jsonlite::fromJSON(body, simplifyVector = FALSE), error = function(e) list())
    rows <- collect_flexible_rows(payload)
    reported_rows_from_flexible(symbol, rows, "earningsapi")
  })
}

fetch_api_ninjas_reported <- function(symbols) {
  api_key <- optional_key("API_NINJAS_KEY", "API_NINJAS_API_KEY")
  if (!nzchar(api_key)) return(empty_reported_rows())
  purrr::map_dfr(symbols, function(symbol) {
    url <- paste0("https://api.api-ninjas.com/v1/earningscalendar?ticker=", utils::URLencode(symbol, reserved = TRUE))
    rows <- optional_json_request(url, "api_ninjas", "reported", 1, headers = list("X-Api-Key" = api_key))
    reported_rows_from_flexible(symbol, rows %||% list(), "api_ninjas")
  })
}

fetch_twelve_reported <- function(symbols) {
  api_key <- optional_key("TWELVE_DATA_API_KEY")
  symbols <- normalize_tickers(symbols)
  if (!nzchar(api_key) || !length(symbols)) return(empty_reported_rows())
  urls <- stats::setNames(
    paste0("https://api.twelvedata.com/earnings?symbol=", utils::URLencode(symbols, reserved = TRUE), "&apikey=", utils::URLencode(api_key, reserved = TRUE)),
    symbols
  )
  responses <- fetch_urls_parallel(urls, timeout = 8, max_active = 10)
  purrr::map_dfr(symbols, function(symbol) {
    response <- responses[[symbol]] %||% NULL
    if (!is_successful_response(response)) return(empty_reported_rows())
    body <- httr2::resp_body_string(response)
    if (contains_provider_error(body)) return(empty_reported_rows())
    payload <- tryCatch(jsonlite::fromJSON(body, simplifyVector = FALSE), error = function(e) list())
    rows <- collect_flexible_rows(payload)
    reported_rows_from_flexible(symbol, rows, "twelve_data")
  })
}

reported_rows_from_flexible <- function(symbol, rows, provider) {
  if (is.null(rows) || !length(rows)) return(empty_reported_rows())
  if (is.data.frame(rows)) rows <- split(rows, seq_len(nrow(rows)))
  purrr::map_dfr(head(rows, 12), function(row) {
    row_symbol <- flexible_field_string(row, "ticker", "symbol")
    if (!nzchar(row_symbol)) row_symbol <- symbol
    reported_row_from_fields(
      symbol = row_symbol,
      company = company_name_for_symbol(symbol),
      report_date = flexible_field_string(row, "date", "reportdate", "reportDate", "report_date", "reportedDate", "reported_date", "pricedate", "priceDate"),
      estimate = flexible_field_string(row, "epsEstimate", "eps_estimate", "estimatedEPS", "estimated_eps", "estimate"),
      actual = flexible_field_string(row, "epsActual", "eps_actual", "actualEPS", "actual_eps", "reportedEPS", "reported_eps", "eps", "actual"),
      provider = provider,
      source_url = ""
    )
  })
}

reported_row_from_fields <- function(symbol, company, report_date, estimate, actual, provider, source_url = "") {
  symbol <- normalize_tickers(symbol)
  if (!length(symbol)) return(empty_reported_rows())
  date <- parse_provider_date(report_date)
  if (is.na(date)) return(empty_reported_rows())
  estimate_num <- clean_provider_numeric(estimate)
  actual_num <- clean_provider_numeric(actual)
  surprise <- if (!is.na(estimate_num) && !is.na(actual_num)) actual_num - estimate_num else NA_real_
  surprise_pct <- if (!is.na(surprise) && estimate_num != 0) (surprise / abs(estimate_num)) * 100 else NA_real_
  beat_miss <- dplyr::case_when(
    is.na(surprise) ~ "",
    surprise > 0 ~ "Beat",
    surprise < 0 ~ "Miss",
    TRUE ~ "Meet"
  )
  tibble::tibble(
    symbol = symbol[[1]],
    company_name = ifelse(nzchar(company), company, "Unresolved"),
    report_date = as.character(date),
    fiscal_quarter = paste0("Q", lubridate::quarter(date), " FY", lubridate::year(date)),
    eps_estimate = ifelse(is.na(estimate_num), "", as.character(estimate_num)),
    eps_actual = ifelse(is.na(actual_num), "", as.character(actual_num)),
    beat_miss = beat_miss,
    surprise_pct = ifelse(is.na(surprise_pct), "", as.character(round(surprise_pct, 2))),
    source_provider = provider,
    source_url = source_url,
    fetched_at = format(Sys.time(), "%Y-%m-%d %H:%M:%S")
  )
}

optional_json_payload <- function(url, provider, feature, symbols_checked = 1, headers = list()) {
  response <- tryCatch({
    req <- httr2::request(url) |>
      httr2::req_user_agent("EarningsIntel open-source Shiny app") |>
      httr2::req_timeout(8)
    for (name in names(headers)) {
      req <- do.call(httr2::req_headers, c(list(req), stats::setNames(list(headers[[name]]), name)))
    }
    httr2::req_perform(req)
  }, error = function(e) NULL)
  if (!is_successful_response(response)) {
    append_provider_run(provider, feature, "optional", symbols_checked, status = "provider_unavailable", message = paste(provider, "request unavailable"))
    return(list())
  }
  body <- httr2::resp_body_string(response)
  if (contains_provider_error(body)) {
    append_provider_run(provider, feature, "optional", symbols_checked, status = "provider_limited", message = paste(provider, "response was not usable"))
    return(list())
  }
  payload <- tryCatch(jsonlite::fromJSON(body, simplifyVector = FALSE), error = function(e) list())
  if (is.list(payload) && length(payload)) payload else list()
}

optional_json_request <- function(url, provider, feature, symbols_checked = 1, headers = list()) {
  payload <- optional_json_payload(url, provider, feature, symbols_checked, headers)
  if (!length(payload)) return(NULL)
  if (is.data.frame(payload) || (is.list(payload) && all(vapply(payload, is.list, logical(1))))) return(payload)
  rows <- list()
  collect_flexible_rows(payload, rows)
}

optional_flexible_earnings_rows <- function(url, provider, symbol) {
  payload <- optional_json_payload(url, provider, "reported", 1)
  rows <- list()
  collect_flexible_rows(payload, rows)
}

collect_flexible_rows <- function(value, rows = list()) {
  out <- rows
  walk_value <- function(x) {
    if (is.data.frame(x)) {
      split(x, seq_len(nrow(x))) |> purrr::walk(walk_value)
      return(invisible(NULL))
    }
    if (is.list(x)) {
      if (looks_like_earnings_row(x)) {
        out[[length(out) + 1]] <<- x
      }
      purrr::walk(x, walk_value)
    }
  }
  walk_value(value)
  out
}

looks_like_earnings_row <- function(row) {
  nzchar(flexible_field_string(row, "date", "reportdate", "reportDate", "report_date", "reportedDate", "reported_date", "pricedate", "priceDate")) &&
    nzchar(paste0(
      flexible_field_string(row, "epsEstimate", "eps_estimate", "estimatedEPS", "estimated_eps", "estimate"),
      flexible_field_string(row, "epsActual", "eps_actual", "actualEPS", "actual_eps", "reportedEPS", "reported_eps", "eps", "actual")
    ))
}

flexible_field_string <- function(row, ...) {
  keys <- c(...)
  if (is.null(row)) return("")
  for (key in keys) {
    for (actual in names(row)) {
      if (tolower(actual) == tolower(key)) {
        value <- row[[actual]]
        if (is.null(value) || length(value) == 0) return("")
        value <- as.character(value[[1]])
        value <- trimws(value)
        if (!nzchar(value) || tolower(value) %in% c("none", "null", "n/a", "na", "-", "--")) return("")
        if (contains_provider_error(value)) return("")
        return(value)
      }
    }
  }
  ""
}

hydrate_upcoming_companies <- function(rows) {
  if (!nrow(rows)) return(rows)
  rows$company_name <- ifelse(nzchar(rows$company_name) & rows$company_name != "Unresolved", rows$company_name, vapply(rows$symbol, company_name_for_symbol, character(1)))
  rows
}

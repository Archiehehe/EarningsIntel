parse_nasdaq_earnings_html <- function(html) {
  doc <- tryCatch(rvest::read_html(html), error = function(e) NULL)
  if (is.null(doc)) {
    return(empty_upcoming_rows())
  }
  tables <- tryCatch(rvest::html_table(doc, fill = TRUE), error = function(e) list())
  if (!length(tables)) {
    return(empty_upcoming_rows())
  }
  raw <- tables[[1]]
  names(raw) <- tolower(gsub("[^a-zA-Z0-9]+", "_", names(raw)))
  symbol_col <- names(raw)[names(raw) %in% c("symbol", "ticker")][1]
  date_col <- names(raw)[grepl("date", names(raw))][1]
  company_col <- names(raw)[grepl("company|name", names(raw))][1]
  eps_col <- names(raw)[grepl("eps", names(raw))][1]
  if (is.na(symbol_col) || is.na(date_col)) {
    return(empty_upcoming_rows())
  }
  symbols <- toupper(trimws(as.character(raw[[symbol_col]])))
  valid <- grepl("^[A-Z][A-Z0-9.-]{0,14}$", symbols) & grepl("[A-Z]", symbols)
  raw <- raw[valid, , drop = FALSE]
  symbols <- symbols[valid]
  if (!length(symbols)) {
    return(empty_upcoming_rows())
  }
  tibble::tibble(
    symbol = symbols,
    company_name = if (!is.na(company_col)) as.character(raw[[company_col]]) else "Unresolved",
    event_date = as.character(vapply(raw[[date_col]], function(x) as.character(parse_provider_date(x)), character(1))),
    eps_estimate = if (!is.na(eps_col)) as.character(vapply(raw[[eps_col]], clean_provider_numeric, numeric(1))) else "",
    event_status = "ESTIMATED",
    confidence_status = "MEDIUM",
    source_provider = "nasdaq_parser",
    source_url = "",
    notes = "",
    fetched_at = format(Sys.time(), "%Y-%m-%d %H:%M:%S"),
    source_conflict = "FALSE"
  ) |>
    dplyr::filter(nzchar(.data$symbol), !is.na(as.Date(.data$event_date)))
}

parse_nasdaq_symbol_page <- function(symbol, html, source_url = "") {
  symbol <- normalize_tickers(symbol)
  if (!length(symbol)) {
    return(empty_upcoming_rows())
  }
  symbol <- symbol[[1]]
  text <- htmltools::htmlEscape(html, attribute = FALSE)
  raw <- html
  company <- parse_nasdaq_company(symbol, raw)
  event_date <- parse_nasdaq_event_date(raw)
  if (is.na(event_date)) {
    return(empty_upcoming_rows())
  }
  eps <- parse_nasdaq_eps(raw)
  tibble::tibble(
    symbol = symbol,
    company_name = ifelse(nzchar(company), company, company_name_for_symbol(symbol)),
    event_date = as.character(event_date),
    eps_estimate = ifelse(is.na(eps), "", as.character(eps)),
    event_status = "ESTIMATED",
    confidence_status = "MEDIUM",
    source_provider = "nasdaq_parser",
    source_url = source_url,
    notes = "Estimated from Nasdaq public earnings page.",
    fetched_at = format(Sys.time(), "%Y-%m-%d %H:%M:%S"),
    source_conflict = "FALSE"
  )
}

parse_nasdaq_company <- function(symbol, html) {
  patterns <- c(
    paste0("(?is)<h1[^>]*>\\s*([^<]*\\(", symbol, "\\)[^<]*)</h1>"),
    "(?is)<title>\\s*([^|<]+?)\\s*(?:\\||</title>)"
  )
  for (pattern in patterns) {
    hit <- regmatches(html, regexpr(pattern, html, perl = TRUE))
    if (length(hit) && nzchar(hit)) {
      value <- sub(pattern, "\\1", hit, perl = TRUE)
      value <- clean_html_text(value)
      value <- trimws(sub("Earnings Report Date$", "", value, ignore.case = TRUE))
      if (nzchar(value)) {
        return(value)
      }
    }
  }
  ""
}

parse_nasdaq_event_date <- function(html) {
  keys <- c("earningsDate", "earnings_date", "earningsAnnouncement", "earningsAnnouncementDate", "reportDate", "nextEarningsDate", "nextReportDate")
  for (key in keys) {
    pattern <- paste0('(?i)"', key, '"\\s*:\\s*"([^"]+)"')
    matches <- gregexpr(pattern, html, perl = TRUE)
    values <- regmatches(html, matches)[[1]]
    for (value in values) {
      candidate <- sub(pattern, "\\1", value, perl = TRUE)
      parsed <- parse_provider_date(clean_html_text(candidate))
      if (!is.na(parsed)) {
        return(parsed)
      }
    }
  }
  patterns <- c(
    "(?is)Earnings Date.{0,800}?((?:Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Sept|Oct|Nov|Dec)[a-z]*\\.?\\s+\\d{1,2},\\s+\\d{4})",
    "(?is)Earnings Date.{0,800}?(\\d{4}-\\d{2}-\\d{2})",
    "(?is)Earnings Date.{0,800}?(\\d{1,2}/\\d{1,2}/\\d{4})"
  )
  for (pattern in patterns) {
    hit <- regmatches(html, regexpr(pattern, html, perl = TRUE))
    if (length(hit) && nzchar(hit)) {
      candidate <- sub(pattern, "\\1", hit, perl = TRUE)
      parsed <- parse_provider_date(clean_html_text(candidate))
      if (!is.na(parsed)) {
        return(parsed)
      }
    }
  }
  as.Date(NA)
}

parse_nasdaq_eps <- function(html) {
  patterns <- c(
    '(?i)"(?:epsForecast|epsEstimate|estimatedEPS|consensusEPS|estimate)"\\s*:\\s*"?\\$?(-?\\d+(?:\\.\\d+)?)',
    "(?is)Estimated EPS.{0,200}?\\$?(-?\\d+(?:\\.\\d+)?)"
  )
  for (pattern in patterns) {
    hit <- regmatches(html, regexpr(pattern, html, perl = TRUE))
    if (length(hit) && nzchar(hit)) {
      value <- sub(pattern, "\\1", hit, perl = TRUE)
      parsed <- clean_provider_numeric(value)
      if (!is.na(parsed)) {
        return(parsed)
      }
    }
  }
  NA_real_
}

clean_html_text <- function(value) {
  value <- gsub("<[^>]+>", " ", value)
  value <- gsub("\\\\u002F", "/", value)
  value <- gsub("\\\\/", "/", value)
  value <- gsub("\\\\u0026", "&", value)
  value <- gsub("&nbsp;|&#160;", " ", value)
  value <- gsub("\\s+", " ", value)
  trimws(value)
}

fetch_nasdaq_upcoming <- function(symbols, allow_symbol_pages = TRUE) {
  symbols <- normalize_tickers(symbols)
  if (!length(symbols)) {
    return(empty_upcoming_rows())
  }
  calendar_rows <- fetch_nasdaq_calendar_api(symbols)
  covered <- character()
  if (nrow(calendar_rows)) {
    covered <- calendar_rows |>
      dplyr::mutate(parsed_date = as.Date(.data$event_date)) |>
      dplyr::filter(!is.na(.data$parsed_date), .data$parsed_date >= Sys.Date()) |>
      dplyr::pull(.data$symbol) |>
      unique()
  }
  symbols <- setdiff(symbols, covered)
  if (!length(symbols) || !isTRUE(allow_symbol_pages)) {
    return(calendar_rows)
  }
  urls <- stats::setNames(
    paste0("https://www.nasdaq.com/market-activity/stocks/", tolower(utils::URLencode(symbols, reserved = TRUE)), "/earnings"),
    symbols
  )
  responses <- fetch_urls_parallel(
    urls,
    user_agent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0 Safari/537.36",
    timeout = 5,
    max_active = min(16, nasdaq_calendar_max_active())
  )
  purrr::map_dfr(symbols, function(symbol) {
    response <- responses[[symbol]] %||% NULL
    if (!is_successful_response(response)) {
      return(empty_upcoming_rows())
    }
    parse_nasdaq_symbol_page(symbol, httr2::resp_body_string(response), urls[[symbol]])
  }) |>
    dplyr::bind_rows(calendar_rows)
}

fetch_nasdaq_calendar_api <- function(symbols, dates = NULL) {
  symbols <- normalize_tickers(symbols)
  if (!length(symbols)) return(empty_upcoming_rows())
  settings <- read_settings()
  if (is.null(dates)) {
    dates <- seq(Sys.Date(), Sys.Date() + settings$calendar_upcoming_days, by = "day")
  }
  dates <- as.Date(dates)
  dates <- dates[lubridate::wday(dates) %in% 2:6]
  date_keys <- format(as.Date(dates), "%Y-%m-%d")
  urls <- stats::setNames(
    paste0("https://api.nasdaq.com/api/calendar/earnings?date=", date_keys),
    date_keys
  )
  responses <- fetch_urls_parallel(
    urls,
    user_agent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0 Safari/537.36",
    timeout = 4,
    max_active = nasdaq_calendar_max_active()
  )
  rows <- purrr::map_dfr(date_keys, function(date_key) {
    response <- responses[[date_key]] %||% NULL
    if (!is_successful_response(response)) return(empty_upcoming_rows())
    parse_nasdaq_calendar_api_response(httr2::resp_body_string(response), date_key, urls[[date_key]])
  })
  if (!nrow(rows)) return(empty_upcoming_rows())
  rows |>
    dplyr::filter(.data$symbol %in% symbols) |>
    dplyr::group_by(.data$symbol, .data$event_date) |>
    dplyr::slice_head(n = 1) |>
    dplyr::ungroup()
}

parse_nasdaq_calendar_api_response <- function(body, date_key, source_url = "") {
  if (contains_provider_error(body)) return(empty_upcoming_rows())
  payload <- tryCatch(jsonlite::fromJSON(body, simplifyVector = FALSE), error = function(e) NULL)
  rows <- payload$data$rows %||% list()
  if (is.null(rows) || !length(rows)) return(empty_upcoming_rows())
  if (is.data.frame(rows)) rows <- split(rows, seq_len(nrow(rows)))
  event_date <- parse_provider_date(date_key)
  if (is.na(event_date)) return(empty_upcoming_rows())
  purrr::map_dfr(rows, function(row) {
    symbol <- toupper(clean_html_text(flexible_field_string(row, "symbol")))
    symbol <- normalize_tickers(symbol)
    if (!length(symbol)) return(empty_upcoming_rows())
    company <- clean_html_text(flexible_field_string(row, "name", "companyName", "company_name"))
    eps <- clean_provider_numeric(flexible_field_string(row, "epsForecast", "eps_forecast", "epsEstimate", "eps_estimate"))
    tibble::tibble(
      symbol = symbol[[1]],
      company_name = ifelse(nzchar(company), company, company_name_for_symbol(symbol[[1]])),
      event_date = as.character(event_date),
      eps_estimate = ifelse(is.na(eps), "", as.character(eps)),
      event_status = "ESTIMATED",
      confidence_status = "MEDIUM",
      source_provider = "nasdaq_calendar_api",
      source_url = source_url,
      notes = "Estimated from Nasdaq public earnings calendar API.",
      fetched_at = format(Sys.time(), "%Y-%m-%d %H:%M:%S"),
      source_conflict = "FALSE"
    )
  })
}

fetch_nasdaq_reported_calendar_api <- function(symbols, days = read_settings()$calendar_reported_days) {
  symbols <- normalize_tickers(symbols)
  if (!length(symbols)) return(empty_reported_rows())
  dates <- seq(Sys.Date() - as.integer(days), Sys.Date(), by = "day")
  dates <- dates[lubridate::wday(dates) %in% 2:6]
  date_keys <- format(as.Date(dates), "%Y-%m-%d")
  urls <- stats::setNames(
    paste0("https://api.nasdaq.com/api/calendar/earnings?date=", date_keys),
    date_keys
  )
  responses <- fetch_urls_parallel(
    urls,
    user_agent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0 Safari/537.36",
    timeout = 4,
    max_active = nasdaq_calendar_max_active()
  )
  rows <- purrr::map_dfr(date_keys, function(date_key) {
    response <- responses[[date_key]] %||% NULL
    if (!is_successful_response(response)) return(empty_reported_rows())
    parse_nasdaq_reported_calendar_api_response(httr2::resp_body_string(response), date_key, urls[[date_key]])
  })
  if (!nrow(rows)) return(empty_reported_rows())
  rows |>
    dplyr::filter(.data$symbol %in% symbols) |>
    merge_reported_events()
}

nasdaq_calendar_max_active <- function() {
  value <- suppressWarnings(as.integer(Sys.getenv("EI_NASDAQ_CALENDAR_MAX_ACTIVE", "64")))
  if (is.na(value) || value < 1L) value <- 64L
  min(value, 96L)
}

parse_nasdaq_reported_calendar_api_response <- function(body, date_key, source_url = "") {
  if (contains_provider_error(body)) return(empty_reported_rows())
  payload <- tryCatch(jsonlite::fromJSON(body, simplifyVector = FALSE), error = function(e) NULL)
  rows <- payload$data$rows %||% list()
  if (is.null(rows) || !length(rows)) return(empty_reported_rows())
  if (is.data.frame(rows)) rows <- split(rows, seq_len(nrow(rows)))
  report_date <- parse_provider_date(date_key)
  if (is.na(report_date)) return(empty_reported_rows())
  purrr::map_dfr(rows, function(row) {
    symbol <- normalize_tickers(toupper(clean_html_text(flexible_field_string(row, "symbol"))))
    if (!length(symbol)) return(empty_reported_rows())
    company <- clean_html_text(flexible_field_string(row, "name", "companyName", "company_name"))
    estimate <- clean_provider_numeric(flexible_field_string(row, "epsForecast", "eps_forecast", "epsEstimate", "eps_estimate"))
    actual <- clean_provider_numeric(flexible_field_string(row, "eps", "epsActual", "eps_actual", "actual"))
    surprise <- clean_provider_numeric(flexible_field_string(row, "surprise", "surprisePct", "surprise_pct"))
    if (is.na(actual) && is.na(estimate)) return(empty_reported_rows())
    beat_miss <- dplyr::case_when(
      !is.na(actual) && !is.na(estimate) && actual > estimate ~ "Beat",
      !is.na(actual) && !is.na(estimate) && actual < estimate ~ "Miss",
      !is.na(actual) && !is.na(estimate) ~ "Meet",
      !is.na(surprise) && surprise > 0 ~ "Beat",
      !is.na(surprise) && surprise < 0 ~ "Miss",
      !is.na(surprise) ~ "Meet",
      TRUE ~ ""
    )
    tibble::tibble(
      symbol = symbol[[1]],
      company_name = ifelse(nzchar(company), company, company_name_for_symbol(symbol[[1]])),
      report_date = as.character(report_date),
      fiscal_quarter = clean_html_text(flexible_field_string(row, "fiscalQuarterEnding", "fiscal_quarter_ending")),
      eps_estimate = ifelse(is.na(estimate), "", as.character(estimate)),
      eps_actual = ifelse(is.na(actual), "", as.character(actual)),
      beat_miss = beat_miss,
      surprise_pct = ifelse(is.na(surprise), "", as.character(surprise)),
      source_provider = "nasdaq_calendar_api_reported",
      source_url = source_url,
      fetched_at = format(Sys.time(), "%Y-%m-%d %H:%M:%S")
    )
  })
}

fetch_nasdaq_insiders <- function(symbols) {
  symbols <- normalize_tickers(symbols)
  if (!length(symbols)) {
    return(empty_insider_transaction_rows())
  }
  purrr::map_dfr(symbols, function(symbol) {
    url <- paste0("https://www.nasdaq.com/market-activity/stocks/", tolower(utils::URLencode(symbol, reserved = TRUE)), "/insider-activity")
    response <- safe_get(url, user_agent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0 Safari/537.36", timeout = 15)
    if (!is_successful_response(response)) {
      return(empty_insider_transaction_rows())
    }
    parse_nasdaq_insider_activity_page(symbol, httr2::resp_body_string(response), url)
  })
}

parse_nasdaq_insider_activity_page <- function(symbol, html, source_url = "") {
  symbol <- normalize_tickers(symbol)
  if (!length(symbol) || nasdaq_insider_unavailable(html)) {
    return(empty_insider_transaction_rows())
  }
  symbol <- symbol[[1]]
  doc <- tryCatch(rvest::read_html(html), error = function(e) NULL)
  if (is.null(doc)) {
    return(empty_insider_transaction_rows())
  }
  tables <- tryCatch(rvest::html_table(doc, fill = TRUE), error = function(e) list())
  if (!length(tables)) {
    return(empty_insider_transaction_rows())
  }
  rows <- purrr::map_dfr(tables, parse_nasdaq_insider_table, symbol = symbol, source_url = source_url)
  if (!nrow(rows)) {
    return(empty_insider_transaction_rows())
  }
  rows |>
    dplyr::distinct(.data$symbol, .data$insider_name, .data$transaction_date, .data$transaction_code, .data$shares, .data$price, .keep_all = TRUE)
}

nasdaq_insider_unavailable <- function(html) {
  text <- tolower(clean_html_text(html))
  unavailable_patterns <- c(
    "data is not available at this time",
    "data is currently not available",
    "premium subscribers",
    "please try again later",
    "forbidden",
    "unauthorized",
    "too many requests"
  )
  any(vapply(unavailable_patterns, function(pattern) grepl(pattern, text, fixed = TRUE), logical(1)))
}

parse_nasdaq_insider_table <- function(table, symbol, source_url = "") {
  if (!nrow(table)) {
    return(empty_insider_transaction_rows())
  }
  names(table) <- normalize_table_names(names(table))
  date_col <- find_named_column(table, c("date", "last_date", "transaction_date", "trade_date"))
  insider_col <- find_named_column(table, c("insider", "insider_name", "owner", "name"))
  txn_col <- find_named_column(table, c("transaction", "transaction_type", "type", "activity"))
  shares_col <- find_named_column(table, c("shares", "shares_traded", "shares_transacted", "qty", "quantity"))
  price_col <- find_named_column(table, c("price", "last_price", "cost", "average_price"))
  value_col <- find_named_column(table, c("value", "transaction_value", "market_value"))
  role_col <- find_named_column(table, c("role", "relation", "relationship", "title"))
  filing_col <- find_named_column(table, c("filing_date", "filed", "date_filed"))

  if (is.na(date_col) || is.na(insider_col) || is.na(txn_col)) {
    return(empty_insider_transaction_rows())
  }

  purrr::map_dfr(seq_len(nrow(table)), function(i) {
    row <- table[i, , drop = FALSE]
    transaction_date <- parse_provider_date(row_value(row, date_col))
    if (is.na(transaction_date)) {
      return(empty_insider_transaction_rows())
    }
    transaction_text <- row_value(row, txn_col)
    code <- nasdaq_transaction_code(transaction_text)
    if (!nzchar(code)) {
      return(empty_insider_transaction_rows())
    }
    classed <- classify_insider_transaction(code)
    shares <- if (!is.na(shares_col)) clean_provider_numeric(row_value(row, shares_col)) else NA_real_
    price <- if (!is.na(price_col)) clean_provider_numeric(row_value(row, price_col)) else NA_real_
    value <- if (!is.na(value_col)) clean_provider_numeric(row_value(row, value_col)) else NA_real_
    if (is.na(value) && !is.na(shares) && !is.na(price)) {
      value <- shares * price
    }
    filing_date <- if (!is.na(filing_col)) parse_provider_date(row_value(row, filing_col)) else transaction_date

    tibble::tibble(
      symbol = symbol,
      insider_name = clean_html_text(row_value(row, insider_col)),
      role = if (!is.na(role_col)) clean_html_text(row_value(row, role_col)) else "",
      transaction_date = as.character(transaction_date),
      transaction_code = code,
      transaction_label = classed$label,
      badge = classed$badge,
      shares = ifelse(is.na(shares), "", as.character(shares)),
      price = ifelse(is.na(price), "", as.character(price)),
      transaction_value = ifelse(is.na(value), "", as.character(value)),
      filing_date = as.character(filing_date),
      source_url = source_url,
      is_open_market = as.character(classed$is_open_market),
      is_buy = as.character(classed$is_buy),
      is_sell = as.character(classed$is_sell),
      updated_at = format(Sys.time(), "%Y-%m-%d %H:%M:%S")
    )
  })
}

normalize_table_names <- function(names) {
  out <- tolower(gsub("[^a-zA-Z0-9]+", "_", names))
  out <- gsub("^_|_$", "", out)
  make.unique(out)
}

find_named_column <- function(table, exact_names) {
  exact <- names(table)[names(table) %in% exact_names][1]
  if (!is.na(exact)) {
    return(exact)
  }
  pattern <- paste(exact_names, collapse = "|")
  fuzzy <- names(table)[grepl(pattern, names(table), ignore.case = TRUE)][1]
  ifelse(is.na(fuzzy), NA_character_, fuzzy)
}

row_value <- function(row, column) {
  if (is.na(column) || !column %in% names(row)) {
    return("")
  }
  as.character(row[[column]][[1]] %||% "")
}

nasdaq_transaction_code <- function(value) {
  value <- tolower(clean_html_text(value))
  dplyr::case_when(
    grepl("\\b(purchase|buy|bought|acquire|acquired|acquisition)\\b", value) ~ "P",
    grepl("\\b(sale|sell|sold|dispose|disposed|disposition)\\b", value) ~ "S",
    grepl("\\b(award|grant)\\b", value) ~ "A",
    grepl("\\b(option|exercise|conversion|convert)\\b", value) ~ "M",
    grepl("\\b(tax|withholding)\\b", value) ~ "F",
    grepl("\\b(gift)\\b", value) ~ "G",
    TRUE ~ ""
  )
}

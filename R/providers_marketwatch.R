parse_marketwatch_earnings_html <- function(html) {
  doc <- tryCatch(rvest::read_html(html), error = function(e) NULL)
  if (is.null(doc)) {
    return(empty_upcoming_rows())
  }
  text <- rvest::html_text2(doc)
  if (contains_provider_error(text)) {
    return(empty_upcoming_rows())
  }
  empty_upcoming_rows()
}

fetch_marketwatch_upcoming <- function(symbols) {
  symbols <- normalize_tickers(symbols)
  if (!length(symbols)) {
    return(empty_upcoming_rows())
  }
  settings <- read_settings()
  dates <- seq(Sys.Date(), Sys.Date() + settings$calendar_upcoming_days, by = "7 days")
  urls <- stats::setNames(
    paste0("https://www.marketwatch.com/tools/earnings/earningscalendar?date=", format(dates, "%Y-%m-%d")),
    format(dates, "%Y-%m-%d")
  )
  responses <- fetch_urls_parallel(urls, user_agent = settings$sec_user_agent, timeout = 5, max_active = 8)
  rows <- purrr::map_dfr(names(urls), function(key) {
    response <- responses[[key]] %||% NULL
    if (!is_successful_response(response)) {
      return(empty_upcoming_rows())
    }
    parse_marketwatch_calendar_page(httr2::resp_body_string(response), urls[[key]])
  })
  rows |>
    dplyr::filter(.data$symbol %in% symbols)
}

parse_marketwatch_calendar_page <- function(html, source_url = "") {
  doc <- tryCatch(rvest::read_html(html), error = function(e) NULL)
  if (is.null(doc)) {
    return(empty_upcoming_rows())
  }
  tables <- tryCatch(rvest::html_table(doc, fill = TRUE), error = function(e) list())
  if (!length(tables)) {
    return(empty_upcoming_rows())
  }
  parsed <- purrr::map_dfr(tables, function(table) {
    names(table) <- tolower(gsub("[^a-zA-Z0-9]+", "_", names(table)))
    symbol_col <- names(table)[names(table) %in% c("symbol", "ticker")][1]
    date_col <- names(table)[grepl("date", names(table))][1]
    company_col <- names(table)[grepl("company|name", names(table))][1]
    eps_col <- names(table)[grepl("eps|estimate", names(table))][1]
    if (is.na(symbol_col) || is.na(date_col)) {
      return(empty_upcoming_rows())
    }
    symbols <- toupper(trimws(as.character(table[[symbol_col]])))
    valid <- grepl("^[A-Z][A-Z0-9.-]{0,14}$", symbols) & grepl("[A-Z]", symbols)
    table <- table[valid, , drop = FALSE]
    symbols <- symbols[valid]
    if (!length(symbols)) {
      return(empty_upcoming_rows())
    }
    tibble::tibble(
      symbol = symbols,
      company_name = if (!is.na(company_col)) as.character(table[[company_col]]) else "Unresolved",
      event_date = as.character(vapply(table[[date_col]], function(x) as.character(parse_provider_date(x)), character(1))),
      eps_estimate = if (!is.na(eps_col)) as.character(vapply(table[[eps_col]], clean_provider_numeric, numeric(1))) else "",
      event_status = "ESTIMATED",
      confidence_status = "MEDIUM",
      source_provider = "marketwatch_parser",
      source_url = source_url,
      notes = "Estimated from public earnings calendar.",
      fetched_at = format(Sys.time(), "%Y-%m-%d %H:%M:%S"),
      source_conflict = "FALSE"
    )
  })
  parsed |> dplyr::filter(nzchar(.data$symbol), !is.na(as.Date(.data$event_date)))
}

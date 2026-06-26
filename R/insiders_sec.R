refresh_insiders_scope <- function(scope, progress_fn = NULL) {
  refresh_insiders_symbols(tracked_symbols(scope), scope, progress_fn = progress_fn)
}

refresh_insiders_symbols <- function(symbols, scope = "manual", progress_fn = NULL) {
  symbols <- normalize_tickers(symbols)
  if (!length(symbols)) {
    append_provider_run("insiders", "insiders", scope, 0, status = "ok", message = "No symbols to refresh.")
    return(list(status = "ok", title = "No symbols.", message = "Add symbols before refreshing insider activity."))
  }
  requested <- length(symbols)
  if (!identical(scope, "single")) {
    limit <- suppressWarnings(as.integer(Sys.getenv("EI_INSIDER_LIMIT", length(symbols))))
    if (is.na(limit) || limit < 1L) limit <- length(symbols)
    symbols <- symbols[seq_len(min(length(symbols), limit))]
  }
  new_rows <- purrr::map_dfr(seq_along(symbols), function(idx) {
    sym <- symbols[[idx]]
    if (is.function(progress_fn)) {
      progress_fn(idx / length(symbols) * 0.9, paste0("Fetching insiders for ", sym))
    }
    refresh_insider_symbol(sym)
  })
  if (is.function(progress_fn)) progress_fn(0.9, "Rebuilding insider summaries...")
  current <- read_store("insider_transactions") |>
    dplyr::filter(!.data$symbol %in% symbols)
  write_store("insider_transactions", dplyr::bind_rows(current, new_rows))
  rebuild_insider_summaries()
  if (is.function(progress_fn)) progress_fn(1.0, "Insider refresh complete")
  append_provider_run("insiders", "insiders", scope, length(symbols), rows_saved = nrow(new_rows), status = "ok", message = "Insider refresh completed using GuruFocus, Nasdaq, and SEC EDGAR.")
  msg <- glue::glue("{length(symbols)} of {requested} symbols checked; {nrow(new_rows)} transactions cached.")
  list(status = "ok", title = "Insider refresh complete.", message = msg)
}

refresh_insider_symbol <- function(symbol) {
  result <- fetch_gurufocus_insiders(symbol)
  if (nrow(result)) return(result)
  result <- fetch_nasdaq_insiders(symbol)
  if (nrow(result)) return(result)
  resolved <- resolve_company(symbol)
  cik <- resolved$cik %||% ""
  if (!nzchar(cik)) return(empty_insider_transaction_rows())
  filings <- sec_recent_ownership_filings(cik)
  if (!nrow(filings)) return(empty_insider_transaction_rows())
  cik_int <- as.integer(gsub("[^0-9]", "", cik))

  primary_urls <- sec_primary_ownership_urls(cik, filings)
  primary_rows <- fetch_and_parse_ownership_urls(symbol, primary_urls$url, primary_urls$filing_date)
  remaining_filings <- filings
  if (nrow(primary_urls)) {
    remaining_filings <- remaining_filings |>
      dplyr::filter(!.data$accession %in% primary_urls$accession)
  }

  accessions <- remaining_filings$accession
  if (!length(accessions)) {
    return(dedupe_insider_rows(primary_rows))
  }
  index_urls <- paste0(
    "https://www.sec.gov/Archives/edgar/data/", cik_int, "/",
    gsub("-", "", accessions), "/index.json"
  )
  index_responses <- fetch_urls_parallel(index_urls,
    user_agent = sec_user_agent(),
    timeout = 6, max_active = 10)
  xml_urls <- character(length(accessions))
  for (i in seq_along(accessions)) {
    resp <- index_responses[[i]]
    if (is.null(resp) || !is_successful_response(resp)) next
    index <- tryCatch(jsonlite::fromJSON(httr2::resp_body_string(resp), simplifyVector = TRUE), error = function(e) NULL)
    if (is.null(index) || is.null(index$directory$item)) next
    item <- index$directory$item
    xml <- item$name[grepl("\\.xml$", item$name, ignore.case = TRUE)]
    xml <- xml[!grepl("FilingSummary", xml, ignore.case = TRUE)]
    if (length(xml)) {
      xml_urls[[i]] <- paste0("https://www.sec.gov/Archives/edgar/data/", cik_int, "/",
                               gsub("-", "", accessions[[i]]), "/", sec_raw_document_path(xml[[1]]))
    }
  }
  valid <- nzchar(xml_urls)
  if (!any(valid)) return(dedupe_insider_rows(primary_rows))
  indexed_rows <- fetch_and_parse_ownership_urls(symbol, xml_urls[valid], remaining_filings$filing_date[valid])
  dedupe_insider_rows(dplyr::bind_rows(primary_rows, indexed_rows))
}

sec_primary_ownership_urls <- function(cik, filings) {
  if (!nrow(filings) || !"primary_document" %in% names(filings)) {
    return(tibble::tibble(accession = character(), url = character(), filing_date = character()))
  }
  cik_int <- as.integer(gsub("[^0-9]", "", cik))
  filings |>
    dplyr::filter(grepl("\\.xml$", .data$primary_document, ignore.case = TRUE)) |>
    dplyr::mutate(
      url = paste0(
        "https://www.sec.gov/Archives/edgar/data/",
        cik_int,
        "/",
        gsub("-", "", .data$accession),
        "/",
        sec_raw_document_path(.data$primary_document)
      )
    ) |>
    dplyr::select("accession", "url", "filing_date")
}

fetch_and_parse_ownership_urls <- function(symbol, urls, filing_dates) {
  urls <- as.character(urls %||% character())
  filing_dates <- as.character(filing_dates %||% character())
  keep <- nzchar(urls)
  if (!any(keep)) return(empty_insider_transaction_rows())
  urls <- urls[keep]
  filing_dates <- filing_dates[keep]
  responses <- fetch_urls_parallel(urls,
    user_agent = sec_user_agent(),
    timeout = 6,
    max_active = 10
  )
  purrr::map_dfr(seq_along(urls), function(i) {
    resp <- responses[[i]]
    if (is.null(resp) || !is_successful_response(resp)) return(empty_insider_transaction_rows())
    parse_ownership_xml(symbol, httr2::resp_body_string(resp), urls[[i]], filing_dates[[i]])
  })
}

dedupe_insider_rows <- function(rows) {
  if (!nrow(rows)) {
    return(empty_insider_transaction_rows())
  }
  rows |>
    dplyr::mutate(
      source_rank = dplyr::case_when(
        grepl("gurufocus", .data$source_url, ignore.case = TRUE) ~ 1L,
        grepl("nasdaq", .data$source_url, ignore.case = TRUE) ~ 2L,
        grepl("sec.gov", .data$source_url, ignore.case = TRUE) ~ 3L,
        TRUE ~ 4L
      )
    ) |>
    dplyr::arrange(.data$source_rank) |>
    dplyr::distinct(.data$symbol, .data$insider_name, .data$transaction_date, .data$transaction_code, .data$shares, .data$price, .keep_all = TRUE) |>
    dplyr::select(-"source_rank")
}

rebuild_insider_summaries <- function() {
  rows <- read_store("insider_transactions")
  if (!nrow(rows)) {
    write_store("insider_summaries", as.data.frame(setNames(rep(list(character()), length(store_schema("insider_summaries"))), store_schema("insider_summaries"))))
    return(invisible(TRUE))
  }
  rows <- rows |>
    dplyr::mutate(
      date = as.Date(.data$transaction_date),
      shares_num = as.numeric(.data$shares),
      is_buy_bool = .data$is_buy == "TRUE",
      is_sell_bool = .data$is_sell == "TRUE",
      is_open_bool = .data$is_open_market == "TRUE"
    )
  summary <- rows |>
    dplyr::group_by(.data$symbol) |>
    dplyr::summarise(
      bought_3m = sum(ifelse(.data$date >= Sys.Date() - 90 & .data$is_buy_bool & .data$is_open_bool, .data$shares_num, 0), na.rm = TRUE),
      sold_3m = sum(ifelse(.data$date >= Sys.Date() - 90 & .data$is_sell_bool & .data$is_open_bool, .data$shares_num, 0), na.rm = TRUE),
      net_3m = .data$bought_3m - .data$sold_3m,
      net_12m = sum(ifelse(.data$date >= Sys.Date() - 365 & .data$is_buy_bool & .data$is_open_bool, .data$shares_num, 0), na.rm = TRUE) -
        sum(ifelse(.data$date >= Sys.Date() - 365 & .data$is_sell_bool & .data$is_open_bool, .data$shares_num, 0), na.rm = TRUE),
      open_market_buys = sum(.data$is_buy_bool & .data$is_open_bool, na.rm = TRUE),
      open_market_sells = sum(.data$is_sell_bool & .data$is_open_bool, na.rm = TRUE),
      latest_filing = as.character(max(as.Date(.data$filing_date), na.rm = TRUE)),
      summary_label = dplyr::case_when(
        .data$open_market_buys > .data$open_market_sells ~ "Open-market buying",
        .data$open_market_sells > .data$open_market_buys ~ "Open-market selling",
        TRUE ~ "Mixed or non-open-market"
      ),
      updated_at = format(Sys.time(), "%Y-%m-%d %H:%M:%S"),
      .groups = "drop"
    ) |>
    dplyr::mutate(dplyr::across(-c(.data$symbol, .data$summary_label, .data$latest_filing, .data$updated_at), as.character))
  write_store("insider_summaries", summary)
}

sec_company_submissions <- function(cik) {
  cik <- gsub("[^0-9]", "", cik)
  if (!nzchar(cik)) {
    return(NULL)
  }
  cik <- sprintf("%010d", as.integer(cik))
  response <- sec_get(paste0("https://data.sec.gov/submissions/CIK", cik, ".json"))
  if (!is_successful_response(response)) {
    return(NULL)
  }
  tryCatch(jsonlite::fromJSON(httr2::resp_body_string(response), simplifyVector = TRUE), error = function(e) NULL)
}

sec_recent_ownership_filings <- function(cik) {
  submissions <- sec_company_submissions(cik)
  if (is.null(submissions) || is.null(submissions$filings$recent)) {
    return(tibble::tibble())
  }
  recent <- submissions$filings$recent
  rows <- tibble::tibble(
    accession = recent$accessionNumber %||% character(),
    form = recent$form %||% character(),
    filing_date = recent$filingDate %||% character(),
    primary_document = recent$primaryDocument %||% character()
  )
  rows |>
    dplyr::filter(.data$form %in% c("3", "4", "5")) |>
    dplyr::slice_head(n = 20)
}

sec_filing_index <- function(cik, accession) {
  cik_int <- as.integer(gsub("[^0-9]", "", cik))
  accession_clean <- gsub("-", "", accession)
  url <- paste0("https://www.sec.gov/Archives/edgar/data/", cik_int, "/", accession_clean, "/index.json")
  response <- sec_get(url)
  if (!is_successful_response(response)) {
    return(NULL)
  }
  tryCatch(jsonlite::fromJSON(httr2::resp_body_string(response), simplifyVector = TRUE), error = function(e) NULL)
}

sec_ownership_xml_url <- function(cik, accession) {
  index <- sec_filing_index(cik, accession)
  if (is.null(index) || is.null(index$directory$item)) {
    return("")
  }
  item <- index$directory$item
  xml <- item$name[grepl("\\.xml$", item$name, ignore.case = TRUE)]
  xml <- xml[!grepl("FilingSummary", xml, ignore.case = TRUE)]
  if (!length(xml)) {
    return("")
  }
  cik_int <- as.integer(gsub("[^0-9]", "", cik))
  accession_clean <- gsub("-", "", accession)
  paste0("https://www.sec.gov/Archives/edgar/data/", cik_int, "/", accession_clean, "/", sec_raw_document_path(xml[[1]]))
}

parse_ownership_xml <- function(symbol, xml_text, source_url = "", filing_date = "") {
  doc <- tryCatch(xml2::read_xml(xml_text), error = function(e) NULL)
  if (is.null(doc)) {
    return(empty_insider_transaction_rows())
  }
  owner <- xml_first_text(doc, c(
    ".//*[local-name()='rptOwnerName']",
    ".//*[local-name()='reportingOwnerName']"
  ))
  role <- paste(c(
    xml_first_text(doc, ".//*[local-name()='officerTitle']"),
    ifelse(xml_first_text(doc, ".//*[local-name()='isDirector']") == "1", "Director", "")
  ), collapse = " ")
  nodes <- xml2::xml_find_all(doc, ".//*[local-name()='nonDerivativeTransaction']")
  if (!length(nodes)) {
    return(empty_insider_transaction_rows())
  }
  purrr::map_dfr(nodes, function(node) {
    code <- xml_first_text(node, ".//*[local-name()='transactionCode']")
    shares <- clean_provider_numeric(xml_first_text(node, ".//*[local-name()='transactionShares']/*[local-name()='value']"))
    price <- clean_provider_numeric(xml_first_text(node, ".//*[local-name()='transactionPricePerShare']/*[local-name()='value']"))
    shares_num <- suppressWarnings(as.numeric(shares))
    price_num <- suppressWarnings(as.numeric(price))
    classed <- classify_insider_transaction(code)
    transaction_date <- parse_provider_date(xml_first_text(node, ".//*[local-name()='transactionDate']/*[local-name()='value']"))
    if (is.na(transaction_date) || !nzchar(code)) return(empty_insider_transaction_rows())
    tibble::tibble(
      symbol = symbol,
      insider_name = owner %||% "",
      role = trimws(role),
      transaction_date = as.character(transaction_date),
      transaction_code = code,
      transaction_label = classed$label,
      badge = classed$badge,
      shares = ifelse(is.na(shares_num), "", as.character(shares_num)),
      price = ifelse(is.na(price_num), "", as.character(price_num)),
      transaction_value = ifelse(is.na(shares_num) || is.na(price_num), "", as.character(shares_num * price_num)),
      filing_date = filing_date,
      source_url = source_url,
      is_open_market = as.character(classed$is_open_market),
      is_buy = as.character(classed$is_buy),
      is_sell = as.character(classed$is_sell),
      updated_at = format(Sys.time(), "%Y-%m-%d %H:%M:%S")
    )
  })
}

xml_first_text <- function(node, paths) {
  for (path in paths) {
    hit <- tryCatch(xml2::xml_find_first(node, path), error = function(e) NULL)
    if (is.null(hit) || inherits(hit, "xml_missing")) next
    value <- trimws(xml2::xml_text(hit))
    if (nzchar(value)) return(value)
  }
  ""
}

sec_raw_document_path <- function(path) {
  gsub("^xslF345X[0-9]+/", "", path, ignore.case = TRUE)
}

sec_company_facts <- function(cik) {
  cik <- gsub("[^0-9]", "", cik)
  if (!nzchar(cik)) return(NULL)
  cik <- sprintf("%010d", as.integer(cik))
  url <- paste0("https://data.sec.gov/api/xbrl/companyfacts/CIK", cik, ".json")
  response <- sec_get(url, timeout = 15)
  if (!is_successful_response(response)) {
    return(NULL)
  }
  tryCatch(jsonlite::fromJSON(httr2::resp_body_string(response), simplifyVector = FALSE), error = function(e) NULL)
}

fetch_sec_reported <- function(symbols) {
  symbols <- normalize_tickers(symbols)
  if (!length(symbols)) return(empty_reported_rows())

  ciks <- vapply(symbols, function(sym) {
    resolved <- resolve_company(sym)
    resolved$cik %||% ""
  }, character(1), USE.NAMES = FALSE)

  valid <- nzchar(ciks)
  if (!any(valid)) return(empty_reported_rows())

  valid_syms <- symbols[valid]
  valid_ciks <- gsub("[^0-9]", "", ciks[valid])
  urls <- paste0(
    "https://data.sec.gov/api/xbrl/companyfacts/CIK",
    sprintf("%010d", as.integer(valid_ciks)),
    ".json"
  )

  responses <- fetch_urls_parallel(urls, user_agent = sec_user_agent(), timeout = 10, max_active = 5)

  dplyr::bind_rows(lapply(seq_along(valid_syms), function(i) {
    resp <- responses[[i]]
    sym <- valid_syms[[i]]
    cik <- valid_ciks[[i]]
    if (!is_successful_response(resp)) return(empty_reported_rows())
    facts <- tryCatch(jsonlite::fromJSON(httr2::resp_body_string(resp), simplifyVector = FALSE), error = function(e) NULL)
    parse_sec_companyfacts_eps(sym, company_name_for_symbol(sym), cik, facts)
  }))
}

parse_sec_companyfacts_eps <- function(symbol, company_name, cik, facts) {
  if (is.null(facts) || is.null(facts$facts) || is.null(facts$facts$`us-gaap`)) {
    return(empty_reported_rows())
  }
  gaap <- facts$facts$`us-gaap`
  concept_names <- c(
    "EarningsPerShareDiluted",
    "EarningsPerShareBasic",
    "EarningsPerShareBasicAndDiluted"
  )
  concept <- NULL
  concept_name <- ""
  for (name in concept_names) {
    if (!is.null(gaap[[name]])) {
      concept <- gaap[[name]]
      concept_name <- name
      break
    }
  }
  if (is.null(concept) || is.null(concept$units)) {
    return(empty_reported_rows())
  }
  unit_name <- names(concept$units)[grepl("usd.?/shares|usd/shares|usd per share", names(concept$units), ignore.case = TRUE)][1]
  if (is.na(unit_name)) {
    unit_name <- names(concept$units)[1]
  }
  rows <- concept$units[[unit_name]]
  if (is.null(rows) || !length(rows)) {
    return(empty_reported_rows())
  }
  if (is.data.frame(rows)) rows <- split(rows, seq_len(nrow(rows)))
  parsed <- purrr::map_dfr(rows, function(row) {
    form <- flexible_field_string(row, "form")
    fp <- toupper(flexible_field_string(row, "fp"))
    filed <- parse_provider_date(flexible_field_string(row, "filed"))
    end <- parse_provider_date(flexible_field_string(row, "end"))
    val <- clean_provider_numeric(flexible_field_string(row, "val"))
    if (!form %in% c("10-Q", "10-K") || is.na(filed) || is.na(end) || is.na(val)) {
      return(empty_reported_rows())
    }
    quarter <- dplyr::case_when(
      fp %in% c("Q1", "Q2", "Q3") ~ fp,
      fp == "FY" ~ "Q4",
      TRUE ~ paste0("Q", lubridate::quarter(end))
    )
    tibble::tibble(
      symbol = normalize_tickers(symbol)[[1]],
      company_name = ifelse(nzchar(company_name), company_name, "Unresolved"),
      report_date = as.character(filed),
      fiscal_quarter = paste0(quarter, " FY", lubridate::year(end)),
      eps_estimate = "",
      eps_actual = as.character(val),
      beat_miss = "",
      surprise_pct = "",
      source_provider = paste0("sec_companyfacts_", concept_name),
      source_url = paste0("https://data.sec.gov/api/xbrl/companyfacts/CIK", sprintf("%010d", as.integer(gsub("[^0-9]", "", cik))), ".json"),
      fetched_at = format(Sys.time(), "%Y-%m-%d %H:%M:%S")
    )
  })
  if (!nrow(parsed)) return(empty_reported_rows())
  parsed |>
    dplyr::arrange(dplyr::desc(as.Date(.data$report_date))) |>
    dplyr::group_by(.data$symbol, .data$fiscal_quarter) |>
    dplyr::slice_head(n = 1) |>
    dplyr::ungroup() |>
    dplyr::arrange(dplyr::desc(as.Date(.data$report_date))) |>
    dplyr::slice_head(n = 12)
}

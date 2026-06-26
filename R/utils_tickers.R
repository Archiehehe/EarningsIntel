.company_cache <- new.env(parent = emptyenv())

normalize_tickers <- function(text) {
  if (is.null(text) || !length(text)) {
    return(character())
  }
  raw <- paste(text, collapse = " ")
  parts <- unlist(strsplit(raw, "[,\\s\\t\\r\\n]+", perl = TRUE))
  parts <- toupper(trimws(parts))
  parts <- parts[nzchar(parts)]
  valid <- grepl("^[A-Z][A-Z0-9.-]{0,14}$", parts) & grepl("[A-Z]", parts)
  unique(parts[valid])
}

metadata_row <- function(symbol, company_name = "Unresolved", asset_type = "unknown", exchange = "", cik = "", source = "fallback") {
  tibble::tibble(
    symbol = symbol,
    company_name = ifelse(nzchar(company_name), company_name, "Unresolved"),
    asset_type = ifelse(nzchar(asset_type), asset_type, "unknown"),
    exchange = exchange %||% "",
    cik = cik %||% "",
    source = source,
    updated_at = format(Sys.time(), "%Y-%m-%d %H:%M:%S")
  )
}

resolve_company <- function(symbol) {
  symbol <- normalize_tickers(symbol)
  if (!length(symbol)) {
    return(as.list(metadata_row("", "Unresolved")))
  }
  symbol <- symbol[[1]]
  cache_key <- paste0("resolved:", symbol)
  if (exists(cache_key, envir = .company_cache, inherits = FALSE)) {
    return(.company_cache[[cache_key]])
  }

  company_name <- "Unresolved"
  exchange <- ""
  source <- "unresolved"

  fallback_name <- common_company_names(symbol)
  if (nzchar(fallback_name)) {
    company_name <- fallback_name
    source <- "common_lookup"
  }

  cik <- ""
  sec <- sec_company_tickers_cache()
  if (!is.null(sec)) {
    sec_hit <- sec[toupper(sec$ticker) == symbol, , drop = FALSE]
    if (nrow(sec_hit)) {
      cik <- sprintf("%010d", as.integer(sec_hit$cik_str[[1]]))
      if (identical(company_name, "Unresolved") || !nzchar(company_name)) {
        sec_title <- sec_hit$title[[1]] %||% ""
        if (nzchar(sec_title)) {
          company_name <- title_case_company(sec_title)
          source <- "sec_company_tickers"
        }
      }
    }
  }

  use_nasdaq_directory <- toupper(Sys.getenv("EI_USE_NASDAQ_TRADER_DIRECTORY", "false")) %in% c("1", "TRUE", "YES")
  if (use_nasdaq_directory && (!nzchar(exchange) || identical(company_name, "Unresolved") || !nzchar(company_name))) {
    nasdaq <- nasdaq_trader_directory()
    if (!is.null(nasdaq) && nrow(nasdaq)) {
      hit <- nasdaq[nasdaq$symbol == symbol, , drop = FALSE]
      if (nrow(hit)) {
        if (identical(company_name, "Unresolved") || !nzchar(company_name)) {
          company_name <- hit$company_name[[1]]
          source <- "nasdaq_trader"
        }
        exchange <- hit$exchange[[1]] %||% ""
      }
    }
  }

  result <- as.list(metadata_row(
    symbol = symbol,
    company_name = company_name,
    exchange = exchange,
    cik = cik,
    source = source
  ))

  .company_cache[[cache_key]] <- result
  result
}

title_case_company <- function(value) {
  value <- trimws(value %||% "")
  if (!nzchar(value)) return("")
  value <- tolower(value)
  value <- stringr::str_to_title(value)
  value <- gsub("\\bInc\\b", "Inc.", value)
  value <- gsub("\\bCorp\\b", "Corp.", value)
  value <- gsub("\\bCo\\b", "Co.", value)
  value <- gsub("\\bLlc\\b", "LLC", value)
  value <- gsub("\\bPlc\\b", "PLC", value)
  value <- gsub("\\bNv\\b", "NV", value)
  value
}

parse_nasdaq_trader_file <- function(url, sym_col_pattern, default_exchange = "") {
  tmp <- tempfile()
  on.exit(unlink(tmp), add = TRUE)
  tryCatch(suppressWarnings(download.file(url, tmp, method = "auto", quiet = TRUE)), error = function(e) return(NULL))
  if (!file.exists(tmp) || file.size(tmp) < 100) return(NULL)
  txt <- readLines(tmp, warn = FALSE)
  txt <- txt[!grepl("^File Creation", txt)]
  txt <- txt[nzchar(txt)]
  if (length(txt) < 2) return(NULL)
  hdr <- strsplit(txt[1], "|", fixed = TRUE)[[1]]
  sym_col <- grep(sym_col_pattern, hdr, value = FALSE)[1]
  name_col <- grep("Security Name", hdr, value = FALSE)[1]
  exc_col <- grep("^Exchange$", hdr, value = FALSE)[1]
  if (is.na(sym_col) || is.na(name_col)) return(NULL)
  lines <- strsplit(txt[-1], "|", fixed = TRUE)
  syms <- vapply(lines, function(l) {
    if (length(l) >= name_col) toupper(trimws(l[sym_col])) else ""
  }, character(1))
  names <- vapply(lines, function(l) {
    if (length(l) >= name_col) trimws(l[name_col]) else ""
  }, character(1))
  excs <- if (!is.na(exc_col)) {
    vapply(lines, function(l) {
      if (length(l) >= exc_col) trimws(l[exc_col]) else default_exchange
    }, character(1))
  } else {
    rep(default_exchange, length(lines))
  }
  keep <- nzchar(syms)
  data.frame(symbol = syms[keep], company_name = names[keep], exchange = excs[keep], stringsAsFactors = FALSE)
}

nasdaq_trader_directory <- function() {
  if (!is.null(.company_cache$nasdaq_dir)) return(.company_cache$nasdaq_dir)

  parts <- list(
    parse_nasdaq_trader_file("ftp://ftp.nasdaqtrader.com/SymbolDirectory/nasdaqlisted.txt", "^Symbol$", "NASDAQ"),
    parse_nasdaq_trader_file("ftp://ftp.nasdaqtrader.com/SymbolDirectory/otherlisted.txt", "ACT Symbol", "")
  )
  parts <- Filter(Negate(is.null), parts)

  result <- if (length(parts)) do.call(rbind, parts) else data.frame(symbol = character(), company_name = character(), exchange = character(), stringsAsFactors = FALSE)
  .company_cache$nasdaq_dir <- result
  result
}

sec_company_tickers_cache <- local({
  cached <- NULL
  function() {
    if (!is.null(cached)) return(cached)
    path <- file.path(data_dir(), "company_tickers.rds")
    if (file.exists(path)) {
      cached <<- readRDS(path)
      return(cached)
    }
    response <- tryCatch({
      httr2::request("https://www.sec.gov/files/company_tickers.json") |>
        httr2::req_user_agent(sec_user_agent()) |>
        httr2::req_timeout(10) |>
        httr2::req_error(is_error = function(resp) FALSE) |>
        httr2::req_perform()
    }, error = function(e) NULL)
    if (!is_successful_response(response)) return(NULL)
    parsed <- tryCatch({
      raw <- jsonlite::fromJSON(httr2::resp_body_string(response), simplifyVector = FALSE)
      dplyr::bind_rows(lapply(raw, function(x) as.list(x[c("cik_str", "ticker", "title")])))
    }, error = function(e) NULL)
    if (is.null(parsed) || !all(c("ticker", "title", "cik_str") %in% names(parsed))) return(NULL)
    saveRDS(parsed, path)
    cached <<- parsed
    cached
  }
})

common_company_names <- function(symbol) {
  lookup <- c(
    "AAPL" = "Apple Inc.", "ABBV" = "AbbVie Inc.", "AMAT" = "Applied Materials Inc.",
    "AMD" = "Advanced Micro Devices Inc.", "AMZN" = "Amazon.com Inc.",
    "ANET" = "Arista Networks Inc.", "APO" = "Apollo Global Management Inc.",
    "ARES" = "Ares Management Corp.", "ARM" = "Arm Holdings Plc",
    "ASML" = "ASML Holding N.V.", "AVGO" = "Broadcom Inc.",
    "AXP" = "American Express Co.", "BA" = "Boeing Co.",
    "BAC" = "Bank of America Corp.", "BKNG" = "Booking Holdings Inc.",
    "BMY" = "Bristol-Myers Squibb Co.", "BX" = "Blackstone Inc.",
    "C" = "Citigroup Inc.", "CAT" = "Caterpillar Inc.",
    "CRM" = "Salesforce Inc.", "CRWD" = "CrowdStrike Holdings Inc.",
    "CSCO" = "Cisco Systems Inc.", "CVX" = "Chevron Corp.",
    "DHR" = "Danaher Corp.", "DIS" = "Walt Disney Co.",
    "ELV" = "Elevance Health Inc.", "ETN" = "Eaton Corp. Plc",
    "GE" = "General Electric Co.", "GME" = "GameStop Corp.",
    "GOOGL" = "Alphabet Inc.", "GS" = "Goldman Sachs Group Inc.",
    "HD" = "Home Depot Inc.", "HON" = "Honeywell International Inc.",
    "INTC" = "Intel Corp.", "JNJ" = "Johnson & Johnson",
    "JPM" = "JPMorgan Chase & Co.", "KLAC" = "KLA Corp.",
    "KO" = "Coca-Cola Co.", "LLY" = "Eli Lilly and Co.",
    "MA" = "Mastercard Inc.", "MCD" = "McDonald's Corp.",
    "META" = "Meta Platforms Inc.", "MOH" = "Molina Healthcare Inc.",
    "MRK" = "Merck & Co. Inc.", "MRVL" = "Marvell Technology Inc.",
    "MSFT" = "Microsoft Corp.", "MU" = "Micron Technology Inc.",
    "NFLX" = "Netflix Inc.", "NOW" = "ServiceNow Inc.",
    "NSC" = "Norfolk Southern Corp.", "NVDA" = "NVIDIA Corp.",
    "ORCL" = "Oracle Corp.", "PANW" = "Palo Alto Networks Inc.",
    "PEP" = "PepsiCo Inc.", "PFE" = "Pfizer Inc.",
    "PG" = "Procter & Gamble Co.", "PLTR" = "Palantir Technologies Inc.",
    "QCOM" = "Qualcomm Inc.", "SNOW" = "Snowflake Inc.",
    "SNPS" = "Synopsys Inc.", "SOFI" = "SoFi Technologies Inc.",
    "SPOT" = "Spotify Technology S.A.", "T" = "AT&T Inc.",
    "TMO" = "Thermo Fisher Scientific Inc.", "TSLA" = "Tesla Inc.",
    "TSM" = "Taiwan Semiconductor Manufacturing Co.", "UBER" = "Uber Technologies Inc.",
    "UNH" = "UnitedHealth Group Inc.", "UNP" = "Union Pacific Corp.",
    "UPS" = "United Parcel Service Inc.", "V" = "Visa Inc.",
    "VZ" = "Verizon Communications Inc.", "WFC" = "Wells Fargo & Co.",
    "WMT" = "Walmart Inc.", "XOM" = "Exxon Mobil Corp.",
    "ZS" = "Zscaler Inc."
  )
  if (symbol %in% names(lookup)) lookup[[symbol]] else ""
}

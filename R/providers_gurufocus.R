fetch_gurufocus_insiders <- function(symbol) {
  symbol <- normalize_tickers(symbol)
  if (!length(symbol)) {
    return(empty_insider_transaction_rows())
  }
  symbol <- symbol[[1]]
  url <- paste0("https://www.gurufocus.com/insider/summary/", tolower(symbol))
  response <- safe_get(url, user_agent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0 Safari/537.36", timeout = 15)
  if (!is_successful_response(response)) {
    return(empty_insider_transaction_rows())
  }
  parse_gurufocus_insider_page(symbol, httr2::resp_body_string(response), url)
}

parse_gurufocus_insider_page <- function(symbol, html, source_url = "") {
  doc <- tryCatch(rvest::read_html(html), error = function(e) NULL)
  if (is.null(doc)) {
    return(empty_insider_transaction_rows())
  }
  tables <- tryCatch(rvest::html_table(doc, fill = TRUE), error = function(e) list())
  if (!length(tables)) {
    return(empty_insider_transaction_rows())
  }
  purrr::map_dfr(tables, function(tbl) {
    if (!nrow(tbl)) {
      return(empty_insider_transaction_rows())
    }
    names(tbl) <- tolower(gsub("[^a-zA-Z0-9]+", "_", names(tbl)))
    date_col <- find_named_column(tbl, c("date", "trade_date", "transaction_date"))
    insider_col <- find_named_column(tbl, c("insider", "name", "insider_name"))
    txn_col <- find_named_column(tbl, c("transaction", "type", "trans_type"))
    shares_col <- find_named_column(tbl, c("shares", "shares_traded", "qty"))
    price_col <- find_named_column(tbl, c("price", "trade_price"))
    value_col <- find_named_column(tbl, c("value", "amount", "total", "transaction_value"))
    role_col <- find_named_column(tbl, c("role", "title", "relationship"))
    if (is.na(date_col) || is.na(insider_col)) {
      return(empty_insider_transaction_rows())
    }
    purrr::map_dfr(seq_len(nrow(tbl)), function(i) {
      row <- tbl[i, , drop = FALSE]
      transaction_date <- parse_provider_date(row_value(row, date_col))
      if (is.na(transaction_date)) {
        return(empty_insider_transaction_rows())
      }
      insider <- clean_html_text(row_value(row, insider_col))
      if (!nzchar(insider)) {
        return(empty_insider_transaction_rows())
      }
      transaction_text <- if (!is.na(txn_col)) clean_html_text(row_value(row, txn_col)) else ""
      code <- gurufocus_transaction_code(transaction_text)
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
      tibble::tibble(
        symbol = symbol,
        insider_name = insider,
        role = if (!is.na(role_col)) clean_html_text(row_value(row, role_col)) else "",
        transaction_date = as.character(transaction_date),
        transaction_code = code,
        transaction_label = classed$label,
        badge = classed$badge,
        shares = ifelse(is.na(shares), "", as.character(shares)),
        price = ifelse(is.na(price), "", as.character(price)),
        transaction_value = ifelse(is.na(value), "", as.character(value)),
        filing_date = as.character(transaction_date),
        source_url = source_url,
        is_open_market = as.character(classed$is_open_market),
        is_buy = as.character(classed$is_buy),
        is_sell = as.character(classed$is_sell),
        updated_at = format(Sys.time(), "%Y-%m-%d %H:%M:%S")
      )
    })
  })
}

gurufocus_transaction_code <- function(value) {
  value <- tolower(clean_html_text(value %||% ""))
  dplyr::case_when(
    grepl("\\b(buy|purchase|bought)\\b", value) ~ "P",
    grepl("\\b(sell|sale|sold)\\b", value) ~ "S",
    grepl("\\b(grant|award)\\b", value) ~ "A",
    grepl("\\b(option|exercise)\\b", value) ~ "M",
    TRUE ~ ""
  )
}
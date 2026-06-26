classify_insider_transaction <- function(code) {
  code <- toupper(trimws(code %||% ""))
  map <- list(
    P = list(label = "Purchase", badge = "open_market_buy", is_open_market = TRUE, is_buy = TRUE, is_sell = FALSE),
    S = list(label = "Sale", badge = "open_market_sell", is_open_market = TRUE, is_buy = FALSE, is_sell = TRUE),
    A = list(label = "Award/Grant", badge = "award_grant", is_open_market = FALSE, is_buy = FALSE, is_sell = FALSE),
    M = list(label = "Option Exercise/Conversion", badge = "option_exercise", is_open_market = FALSE, is_buy = FALSE, is_sell = FALSE),
    F = list(label = "Tax Withholding/Exercise Price", badge = "tax_withholding", is_open_market = FALSE, is_buy = FALSE, is_sell = FALSE),
    D = list(label = "Disposition to Issuer", badge = "issuer_disposition", is_open_market = FALSE, is_buy = FALSE, is_sell = FALSE),
    G = list(label = "Gift", badge = "gift", is_open_market = FALSE, is_buy = FALSE, is_sell = FALSE)
  )
  map[[code]] %||% list(label = "Other", badge = "other", is_open_market = FALSE, is_buy = FALSE, is_sell = FALSE)
}

empty_insider_transaction_rows <- function() {
  as.data.frame(setNames(rep(list(character()), length(store_schema("insider_transactions"))), store_schema("insider_transactions")))
}

insider_source_label <- function(url) {
  if (!nzchar(url)) return("Unknown")
  url <- tolower(url)
  if (grepl("nasdaq.com", url, fixed = TRUE)) return("Nasdaq insider activity")
  if (grepl("sec.gov", url, fixed = TRUE)) return("SEC filing")
  if (grepl("gurufocus.com", url, fixed = TRUE)) return("Gurufocus")
  "Unknown"
}

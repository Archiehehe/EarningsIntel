company_name_for_symbol <- function(symbol) {
  resolved <- resolve_company(symbol)
  resolved$company_name %||% "Unresolved"
}

company_names_for_symbols <- function(symbols) {
  vapply(symbols, function(s) {
    name <- company_name_for_symbol(s)
    if (nzchar(name) && name != "Unresolved") name else s
  }, character(1), USE.NAMES = FALSE)
}

metadata_for_symbols <- function(symbols) {
  symbols <- normalize_tickers(symbols)
  purrr::map_dfr(symbols, function(symbol) as.data.frame(resolve_company(symbol), stringsAsFactors = FALSE))
}

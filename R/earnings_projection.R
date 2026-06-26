project_next_earning <- function(symbol) {
  symbol <- normalize_tickers(symbol)
  if (!length(symbol)) {
    return(empty_upcoming_rows())
  }
  symbol <- symbol[[1]]
  reported <- read_store("reported_earnings") |>
    dplyr::filter(.data$symbol == !!symbol) |>
    dplyr::mutate(parsed_date = as.Date(.data$report_date)) |>
    dplyr::filter(!is.na(.data$parsed_date)) |>
    dplyr::arrange(dplyr::desc(.data$parsed_date))
  if (!nrow(reported)) {
    return(empty_upcoming_rows())
  }
  projected <- seq(reported$parsed_date[[1]], by = "3 months", length.out = 2)[[2]]
  if (is.na(projected) || projected < Sys.Date() || projected > Sys.Date() + 180) {
    return(empty_upcoming_rows())
  }
  resolved <- resolve_company(symbol)
  tibble::tibble(
    symbol = symbol,
    company_name = resolved$company_name %||% "Unresolved",
    event_date = as.character(projected),
    eps_estimate = "",
    event_status = "PROJECTED",
    confidence_status = "LOW",
    source_provider = "projection_engine",
    source_url = "",
    notes = "Projected from historical reporting cadence; not company-confirmed.",
    fetched_at = format(Sys.time(), "%Y-%m-%d %H:%M:%S"),
    source_conflict = "FALSE"
  )
}

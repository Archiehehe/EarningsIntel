symbols_for_scope <- function(scope) {
  tracked_symbols(match.arg(scope, c("portfolio", "watchlist", "all")))
}

latest_upcoming_lookup <- function(symbols) {
  symbols <- normalize_tickers(symbols)
  upcoming <- read_store("upcoming_earnings") |>
    dplyr::filter(.data$symbol %in% symbols) |>
    dplyr::mutate(date = as.Date(.data$event_date)) |>
    dplyr::filter(!is.na(.data$date), .data$date >= Sys.Date()) |>
    dplyr::arrange(.data$symbol, .data$date) |>
    dplyr::group_by(.data$symbol) |>
    dplyr::slice_head(n = 1) |>
    dplyr::ungroup()
  upcoming
}

portfolio_workspace_table <- function() {
  rows <- read_store("portfolio")
  if (!nrow(rows)) {
    return(tibble::tibble(Ticker = character(), Company = character(), `Latest Earnings` = character(), Action = character()))
  }
  latest <- latest_upcoming_lookup(rows$symbol)
  rows |>
    dplyr::left_join(latest |> dplyr::select(symbol, event_date), by = "symbol") |>
    dplyr::transmute(
      Ticker = vapply(.data$symbol, function(x) html_chr(ui_ticker_pill(x)), character(1)),
      Company = company_names_for_symbols(.data$symbol),
      `Latest Earnings` = vapply(.data$event_date, fmt_date, character(1)),
      Action = vapply(.data$symbol, function(x) html_chr(delete_button(x, "portfolio")), character(1))
    )
}

watchlist_workspace_table <- function() {
  rows <- read_store("watchlist")
  if (!nrow(rows)) {
    return(tibble::tibble(Symbol = character(), Company = character(), `Latest Earnings` = character(), Action = character()))
  }
  latest <- latest_upcoming_lookup(rows$symbol)
  rows |>
    dplyr::left_join(latest |> dplyr::select(symbol, event_date), by = "symbol") |>
    dplyr::transmute(
      Symbol = vapply(.data$symbol, function(x) html_chr(ui_ticker_pill(x)), character(1)),
      Company = company_names_for_symbols(.data$symbol),
      `Latest Earnings` = vapply(.data$event_date, fmt_date, character(1)),
      Action = vapply(.data$symbol, function(x) html_chr(delete_button(x, "watchlist")), character(1))
    )
}

calendar_upcoming_rows <- function(scope) {
  symbols <- symbols_for_scope(scope)
  window <- calendar_upcoming_window()
  read_store("upcoming_earnings") |>
    dplyr::filter(.data$symbol %in% symbols) |>
    dplyr::mutate(date = as.Date(.data$event_date)) |>
    dplyr::filter(
      !is.na(.data$date),
      .data$date >= window[[1]],
      .data$date <= window[[2]],
      .data$event_status %in% c("CONFIRMED", "ESTIMATED", "PROJECTED")
    ) |>
    dplyr::arrange(.data$date)
}

calendar_reported_rows <- function(scope) {
  symbols <- symbols_for_scope(scope)
  window <- calendar_reported_window()
  read_store("reported_earnings") |>
    dplyr::filter(.data$symbol %in% symbols) |>
    dplyr::mutate(date = as.Date(.data$report_date)) |>
    dplyr::filter(!is.na(.data$date), .data$date >= window[[1]], .data$date <= window[[2]]) |>
    dplyr::arrange(dplyr::desc(.data$date))
}

calendar_upcoming_table <- function(scope) {
  rows <- calendar_upcoming_rows(scope)
  if (!nrow(rows)) {
    return(tibble::tibble(Date = character(), Ticker = character(), Company = character(), `EPS Estimate` = character()))
  }
  rows |>
    dplyr::transmute(
      Date = vapply(.data$event_date, fmt_date, character(1)),
      Ticker = vapply(.data$symbol, function(x) html_chr(ui_ticker_pill(x)), character(1)),
      Company = best_company_names(.data$symbol, .data$company_name),
      `EPS Estimate` = vapply(.data$eps_estimate, fmt_num, character(1))
    )
}

calendar_reported_table <- function(scope) {
  symbols <- symbols_for_scope(scope)
  reported <- latest_calendar_reported_by_symbol(scope)
  reactions <- read_store("reaction_windows")
  if (!length(symbols)) {
    return(tibble::tibble(Date = character(), Ticker = character(), Company = character(), Estimate = character(), Actual = character(), `Beat/Miss` = character(), `1D` = character(), `3D` = character(), `1W` = character()))
  }
  base <- tibble::tibble(symbol = symbols)
  base |>
    dplyr::left_join(reported, by = "symbol") |>
    dplyr::left_join(reactions, by = c("symbol", "report_date")) |>
    dplyr::transmute(
      Date = vapply(.data$report_date, fmt_date, character(1)),
      Ticker = vapply(.data$symbol, function(x) html_chr(ui_ticker_pill(x)), character(1)),
      Company = best_company_names(.data$symbol, .data$company_name),
      Estimate = vapply(.data$eps_estimate, fmt_num, character(1)),
      Actual = vapply(.data$eps_actual, fmt_num, character(1)),
      `Beat/Miss` = ifelse(!is.na(.data$beat_miss) & nzchar(.data$beat_miss), .data$beat_miss, dash()),
      `1D` = vapply(.data$reaction_1d, function(x) html_chr(fmt_return(x)), character(1)),
      `3D` = vapply(.data$reaction_3d, function(x) html_chr(fmt_return(x)), character(1)),
      `1W` = vapply(.data$reaction_1w, function(x) html_chr(fmt_return(x)), character(1))
    )
}

latest_calendar_reported_by_symbol <- function(scope) {
  rows <- calendar_reported_rows(scope)
  if (!nrow(rows)) return(empty_reported_rows())
  rows |>
    dplyr::mutate(
      has_actual = has_clean_number(.data$eps_actual),
      has_estimate = has_clean_number(.data$eps_estimate),
      has_beat = !is.na(.data$beat_miss) & nzchar(.data$beat_miss),
      completeness = .data$has_actual * 2 + .data$has_estimate * 2 + .data$has_beat,
      date = as.Date(.data$report_date)
    ) |>
    dplyr::arrange(.data$symbol, dplyr::desc(.data$date)) |>
    dplyr::group_by(.data$symbol) |>
    dplyr::mutate(latest_date = max(.data$date, na.rm = TRUE)) |>
    dplyr::filter(.data$date >= .data$latest_date - 10) |>
    dplyr::arrange(dplyr::desc(.data$completeness), dplyr::desc(.data$date), .by_group = TRUE) |>
    dplyr::slice_head(n = 1) |>
    dplyr::ungroup() |>
    dplyr::select(dplyr::all_of(store_schema("reported_earnings")))
}

calendar_summary <- function(scope) {
  upcoming <- calendar_upcoming_rows(scope)
  reported <- calendar_reported_rows(scope)
  list(
    upcoming = nrow(upcoming),
    reported = nrow(reported),
    next_14 = sum(upcoming$date <= Sys.Date() + 14, na.rm = TRUE),
    projected = sum(upcoming$event_status == "PROJECTED", na.rm = TRUE),
    conflicts = sum(upcoming$source_conflict == "TRUE", na.rm = TRUE) + nrow(read_store("source_conflicts") |> dplyr::filter(.data$symbol %in% symbols_for_scope(scope)))
  )
}

coverage_summary <- function(scope) {
  symbols <- symbols_for_scope(scope)
  cal <- calendar_summary(scope)
  list(
    tracked_symbols = length(symbols),
    upcoming_90 = cal$upcoming,
    reported_90 = cal$reported,
    insider_rows = nrow(read_store("insider_transactions") |> dplyr::filter(.data$symbol %in% symbols))
  )
}

best_company_names <- function(symbols, cached_names = NULL) {
  symbols <- as.character(symbols %||% character())
  if (is.null(cached_names)) cached_names <- rep("", length(symbols))
  cached_names <- as.character(cached_names)
  vapply(seq_along(symbols), function(i) {
    cached <- cached_names[[i]] %||% ""
    if (nzchar(cached) && !identical(cached, "Unresolved")) return(cached)
    name <- company_name_for_symbol(symbols[[i]])
    if (nzchar(name) && !identical(name, "Unresolved")) name else symbols[[i]]
  }, character(1))
}

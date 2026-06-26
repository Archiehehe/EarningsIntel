reaction_for_window <- function(prices, event_date, days) {
  if (!nrow(prices)) {
    return(NA_real_)
  }
  prices <- prices |>
    dplyr::mutate(date = as.Date(.data$date), close_num = as.numeric(.data$close)) |>
    dplyr::filter(!is.na(.data$date)) |>
    dplyr::arrange(.data$date)
  base <- prices |> dplyr::filter(.data$date <= as.Date(event_date)) |> dplyr::slice_tail(n = 1)
  target <- prices |> dplyr::filter(.data$date >= as.Date(event_date) + days) |> dplyr::slice_head(n = 1)
  if (!nrow(base) || !nrow(target) || is.na(base$close_num[[1]]) || is.na(target$close_num[[1]]) || base$close_num[[1]] == 0) {
    return(NA_real_)
  }
  (target$close_num[[1]] / base$close_num[[1]] - 1) * 100
}

calculate_reaction_windows <- function(symbol, event_date) {
  prices <- read_store("prices_cache") |> dplyr::filter(.data$symbol == !!symbol)
  tibble::tibble(
    symbol = symbol,
    report_date = as.character(as.Date(event_date)),
    reaction_1d = as.character(reaction_for_window(prices, event_date, 1)),
    reaction_3d = as.character(reaction_for_window(prices, event_date, 3)),
    reaction_1w = as.character(reaction_for_window(prices, event_date, 5)),
    source_provider = "prices_cache",
    fetched_at = format(Sys.time(), "%Y-%m-%d %H:%M:%S")
  )
}

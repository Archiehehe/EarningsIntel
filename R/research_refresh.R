ensure_research_symbol <- function(symbol, progress_fn = NULL, force = FALSE) {
  symbol <- normalize_tickers(symbol)
  if (!length(symbol)) {
    return(list(status = "ok", title = "No symbol.", message = "Enter a valid ticker."))
  }
  symbol <- symbol[[1]]

  has_earnings <- nrow(read_store("reported_earnings") |> dplyr::filter(.data$symbol == !!symbol)) > 0 ||
    nrow(read_store("upcoming_earnings") |> dplyr::filter(.data$symbol == !!symbol)) > 0
  has_forecast <- nrow(read_store("analyst_forecasts") |> dplyr::filter(.data$symbol == !!symbol)) > 0

  earnings_result <- NULL
  forecast_result <- NULL

  if (force || !has_earnings) {
    if (is.function(progress_fn)) progress_fn(0.05, paste0("Refreshing earnings for ", symbol))
    earnings_result <- refresh_earnings_symbols(symbol, "research", progress_fn = function(value, message) {
      if (is.function(progress_fn)) progress_fn(0.05 + value * 0.7, message)
    })
  }

  if (force || !has_forecast) {
    if (is.function(progress_fn)) progress_fn(0.82, paste0("Refreshing analyst forecast for ", symbol))
    forecast_result <- refresh_forecast_symbols(symbol)
  }

  if (is.function(progress_fn)) progress_fn(1, "Research data ready")
  list(
    status = "ok",
    title = "Research data ready.",
    message = paste(c(earnings_result$message %||% "", forecast_result$message %||% ""), collapse = " ")
  )
}

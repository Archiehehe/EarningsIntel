parse_provider_date <- function(x) {
  if (is.null(x) || length(x) == 0) {
    return(as.Date(NA))
  }
  x <- trimws(as.character(x[[1]]))
  if (!nzchar(x) || tolower(x) %in% c("unknown", "tba", "tbd", "na", "n/a", "-") || contains_provider_error(x)) {
    return(as.Date(NA))
  }
  parsed <- suppressWarnings(lubridate::parse_date_time(
    x,
    orders = c("ymd", "mdy", "dmy", "b d y", "B d y", "b d, y", "B d, y", "Ymd HMS", "Ymd")
  ))
  if (is.na(parsed)) {
    return(as.Date(NA))
  }
  as.Date(parsed)
}

calendar_upcoming_window <- function(days = read_settings()$calendar_upcoming_days) {
  c(Sys.Date(), Sys.Date() + as.integer(days))
}

calendar_reported_window <- function(days = read_settings()$calendar_reported_days) {
  c(Sys.Date() - as.integer(days), Sys.Date())
}

dash <- function() "\u2014"

fmt_missing <- function(x) {
  if (is.null(x) || !length(x) || is.na(x) || !nzchar(as.character(x))) dash() else as.character(x)
}

fmt_date <- function(x) {
  parsed <- parse_provider_date(x)
  if (is.na(parsed)) dash() else format(parsed, "%b %d, %Y")
}

fmt_num <- function(x, digits = 2) {
  value <- clean_provider_numeric(x)
  if (is.na(value)) {
    return(dash())
  }
  scales::number(value, accuracy = 10^-digits)
}

fmt_money <- function(x) {
  value <- clean_provider_numeric(x)
  if (is.na(value)) dash() else scales::dollar(value, accuracy = 0.01)
}

fmt_return <- function(x) {
  value <- clean_provider_numeric(x)
  if (is.na(value)) {
    return(htmltools::span(class = "muted-cell", dash()))
  }
  class <- if (value > 0) "return-pos" else if (value < 0) "return-neg" else "return-flat"
  htmltools::span(class = class, scales::percent(value / 100, accuracy = 0.1))
}

status_badge <- function(status) {
  status <- toupper(fmt_missing(status))
  class <- switch(
    status,
    "CONFIRMED" = "badge-confirmed",
    "ESTIMATED" = "badge-estimated",
    "PROJECTED" = "badge-projected",
    "CONFLICTING" = "badge-conflict",
    "NO_DATA" = "badge-muted",
    "UNKNOWN" = "badge-muted",
    "badge-muted"
  )
  htmltools::span(class = paste("status-badge", class), status)
}

html_chr <- function(tag) {
  as.character(htmltools::tagList(tag))
}

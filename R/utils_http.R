safe_get <- function(url, user_agent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0 Safari/537.36", timeout = 8) {
  tryCatch({
    httr2::request(url) |>
      httr2::req_user_agent(user_agent) |>
      httr2::req_timeout(timeout) |>
      httr2::req_error(is_error = function(resp) FALSE) |>
      httr2::req_perform()
  }, error = function(e) {
    NULL
  })
}

sec_get <- function(url, timeout = 10) {
  safe_get(url, user_agent = sec_user_agent(), timeout = timeout)
}

sec_user_agent <- function() {
  value <- tryCatch(read_settings()$sec_user_agent %||% "", error = function(e) "")
  if (grepl("anomalyco|github\\.com", value, ignore.case = TRUE)) {
    value <- ""
  }
  if (nzchar(value)) value else "EarningsIntel open-source Shiny app contact@example.com"
}

fetch_urls_parallel <- function(urls, user_agent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0 Safari/537.36", timeout = 8, max_active = 10) {
  if (!length(urls)) return(list())
  reqs <- lapply(urls, function(url) {
    httr2::request(url) |>
      httr2::req_user_agent(user_agent) |>
      httr2::req_timeout(timeout) |>
      httr2::req_error(is_error = function(resp) FALSE)
  })
  responses <- tryCatch(
    httr2::req_perform_parallel(reqs, on_error = "return", max_active = max_active),
    error = function(e) NULL
  )
  if (is.null(responses) || !length(responses)) return(list())
  stats::setNames(responses, names(urls) %||% as.character(seq_along(responses)))
}

sanitize_provider_message <- function(x, max_chars = 220) {
  if (is.null(x) || !length(x)) {
    return("")
  }
  x <- paste(as.character(x), collapse = "; ")
  x <- gsub("[\r\n\t]+", " ", x)
  x <- gsub("(?i)(api[_-]?key|token|authorization)=[^ ]+", "\\1=<redacted>", x, perl = TRUE)
  substr(x, 1, max_chars)
}

is_successful_response <- function(resp) {
  inherits(resp, "httr2_response") && httr2::resp_status(resp) < 400
}

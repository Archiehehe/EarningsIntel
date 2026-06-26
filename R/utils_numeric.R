provider_error_patterns <- function() {
  c(
    "premium subscribers",
    "visit pricing",
    "upgrade",
    "api-ninjas.com/pricing",
    "not available",
    "error",
    "forbidden",
    "unauthorized",
    "rate limit",
    "too many requests",
    "raw JSON error",
    "<html",
    "</"
  )
}

contains_provider_error <- function(x) {
  x <- tolower(as.character(x %||% ""))
  any(vapply(provider_error_patterns(), function(pattern) grepl(tolower(pattern), x, fixed = TRUE), logical(1)))
}

clean_provider_numeric <- function(x) {
  if (is.null(x) || length(x) == 0) {
    return(NA_real_)
  }
  x <- as.character(x[[1]])
  x <- trimws(x)
  if (!nzchar(x) || tolower(x) %in% c("-", "n/a", "na", "null", "none")) {
    return(NA_real_)
  }
  if (contains_provider_error(x)) {
    return(NA_real_)
  }
  negative_parentheses <- grepl("^\\(.*\\)$", x)
  cleaned <- gsub("[,$%]", "", x)
  cleaned <- gsub("[^0-9.\\-]", "", cleaned)
  if (!nzchar(cleaned) || cleaned %in% c("-", ".", "-.")) {
    return(NA_real_)
  }
  value <- suppressWarnings(as.numeric(cleaned))
  if (negative_parentheses && !is.na(value) && value > 0) -value else value
}

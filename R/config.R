app_theme <- function() {
  bslib::bs_theme(
    version = 5,
    bootswatch = NULL,
    bg = "#000000",
    fg = "#e8eef8",
    primary = "#60a5fa",
    secondary = "#94a3b8",
    success = "#4ade80",
    danger = "#fb7185",
    warning = "#fcd34d",
    info = "#94a3b8",
    base_font = bslib::font_google("Inter"),
    heading_font = bslib::font_google("Inter")
  )
}

default_settings <- function() {
  list(
    calendar_upcoming_days = 90,
    calendar_reported_days = 90,
    ticker_history_quarters = 12,
    cache_ttl_hours = 24,
    sec_user_agent = "EarningsIntel open-source Shiny app contact@example.com",
    batch_size = 10,
    provider_priority = c("cache", "finnhub_calendar", "fmp_calendar", "sec_edgar", "projection_engine")
  )
}

provider_key_names <- function() {
  c(
    "API_NINJAS_KEY",
    "API_NINJAS_API_KEY",
    "FMP_API_KEY",
    "FINNHUB_API_KEY",
    "ALPHA_VANTAGE_API_KEY",
    "TWELVE_DATA_API_KEY",
    "EARNINGS_API_KEY",
    "FRED_API_KEY",
    "SIMFIN_API_KEY",
    "SENTISENSE_API_KEY",
    "SEC_API_KEY"
  )
}

load_local_provider_env <- function(path = ".Renviron") {
  if (!file.exists(path)) {
    return(invisible(FALSE))
  }

  allowed <- provider_key_names()
  lines <- readLines(path, warn = FALSE, encoding = "UTF-8")
  for (line in lines) {
    clean <- trimws(line)
    if (!nzchar(clean) || startsWith(clean, "#") || !grepl("=", clean, fixed = TRUE)) {
      next
    }

    key <- trimws(sub("=.*$", "", clean))
    if (!key %in% allowed || nzchar(Sys.getenv(key, unset = ""))) {
      next
    }

    value <- sub("^[^=]*=", "", clean)
    value <- trimws(value)
    value <- sub('^"(.*)"$', "\\1", value)
    value <- sub("^'(.*)'$", "\\1", value)
    if (nzchar(value)) {
      do.call(Sys.setenv, stats::setNames(list(value), key))
    }
  }

  invisible(TRUE)
}

ensure_provider_env_loaded <- local({
  loaded <- FALSE
  function() {
    if (!loaded) {
      load_local_provider_env()
      loaded <<- TRUE
    }
    invisible(TRUE)
  }
})

configured_provider_keys <- function() {
  ensure_provider_env_loaded()
  keys <- provider_key_names()
  keys[nzchar(Sys.getenv(keys, unset = ""))]
}

provider_key <- function(...) {
  ensure_provider_env_loaded()
  keys <- c(...)
  for (key in keys) {
    value <- Sys.getenv(key, unset = "")
    if (nzchar(value)) {
      return(value)
    }
  }
  ""
}

optional_api_keys <- provider_key_names
configured_optional_apis <- configured_provider_keys
optional_key <- provider_key

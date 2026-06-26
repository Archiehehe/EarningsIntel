data_dir <- function() {
  if (is_deployed_runtime()) {
    return(file.path(tempdir(), "earnings-intel-data"))
  }
  "data"
}

is_deployed_runtime <- function() {
  deployed_keys <- c(
    "SHINY_PORT",
    "SHINY_SERVER_VERSION",
    "SHINYAPPS_ACCOUNT",
    "SHINYAPPS_APP_NAME",
    "SHINYAPPS_APP_ID",
    "R_CONFIG_ACTIVE",
    "CONNECT_SERVER",
    "RS_CONNECT_SERVER"
  )
  any(nzchar(Sys.getenv(deployed_keys, unset = "")))
}

device_id <- function() {
  domain <- shiny::getDefaultReactiveDomain()
  if (is.null(domain)) return("_shared")
  id <- domain$input$device_id %||% ""
  if (!nzchar(id)) {
    token <- domain$token %||% paste0("session_", as.integer(Sys.time()))
    return(paste0("_session_", gsub("[^A-Za-z0-9_-]", "", token)))
  }
  gsub("[^A-Za-z0-9_-]", "", id)
}

device_dir <- function() {
  file.path(data_dir(), "devices", device_id())
}

store_paths <- function() {
  dev <- device_dir()
  c(
    portfolio = file.path(dev, "portfolio.csv"),
    watchlist = file.path(dev, "watchlist.csv"),
    upcoming_earnings = file.path(data_dir(), "upcoming_earnings.csv"),
    reported_earnings = file.path(data_dir(), "reported_earnings.csv"),
    reaction_windows = file.path(data_dir(), "reaction_windows.csv"),
    insider_transactions = file.path(data_dir(), "insider_transactions.csv"),
    insider_summaries = file.path(data_dir(), "insider_summaries.csv"),
    prices_cache = file.path(data_dir(), "prices_cache.csv"),
    provider_runs = file.path(data_dir(), "provider_runs.csv"),
    source_conflicts = file.path(data_dir(), "source_conflicts.csv"),
    analyst_forecasts = file.path(data_dir(), "analyst_forecasts.csv"),
    news_items = file.path(data_dir(), "news_items.csv")
  )
}

store_schema <- function(name) {
  schemas <- list(
    portfolio = c("symbol", "company_name", "asset_type", "exchange", "cik", "notes", "added_at", "updated_at"),
    watchlist = c("symbol", "company_name", "asset_type", "exchange", "cik", "notes", "added_at", "updated_at"),
    upcoming_earnings = c("symbol", "company_name", "event_date", "eps_estimate", "event_status", "confidence_status", "source_provider", "source_url", "notes", "fetched_at", "source_conflict"),
    reported_earnings = c("symbol", "company_name", "report_date", "fiscal_quarter", "eps_estimate", "eps_actual", "beat_miss", "surprise_pct", "source_provider", "source_url", "fetched_at"),
    reaction_windows = c("symbol", "report_date", "reaction_1d", "reaction_3d", "reaction_1w", "source_provider", "fetched_at"),
    insider_transactions = c("symbol", "insider_name", "role", "transaction_date", "transaction_code", "transaction_label", "badge", "shares", "price", "transaction_value", "filing_date", "source_url", "is_open_market", "is_buy", "is_sell", "updated_at"),
    insider_summaries = c("symbol", "bought_3m", "sold_3m", "net_3m", "net_12m", "open_market_buys", "open_market_sells", "latest_filing", "summary_label", "updated_at"),
    prices_cache = c("symbol", "date", "close", "source_provider", "fetched_at"),
    provider_runs = c("run_id", "started_at", "finished_at", "provider", "feature", "scope", "symbols_checked", "rows_seen", "rows_saved", "rows_skipped", "failures", "status", "message"),
    source_conflicts = c("symbol", "field", "source_a", "value_a", "source_b", "value_b", "detected_at", "severity", "notes"),
    analyst_forecasts = c("symbol", "company_name", "consensus", "high", "low", "median", "current_price", "upside_pct", "rating", "total_analysts", "source", "fetched_at"),
    news_items = c("symbol", "headline", "url", "source_name", "published_at", "summary", "fetched_at")
  )
  schemas[[name]]
}

initialize_storage <- function() {
  if (!dir.exists(data_dir())) {
    dir.create(data_dir(), recursive = TRUE)
  }
  shared_names <- setdiff(names(store_paths()), c("portfolio", "watchlist"))
  for (name in shared_names) {
    path <- store_paths()[[name]]
    if (!file.exists(path)) {
      dir.create(dirname(path), recursive = TRUE, showWarnings = FALSE)
      readr::write_csv(as.data.frame(setNames(rep(list(character()), length(store_schema(name))), store_schema(name))), path)
    }
  }
  settings_path <- file.path(data_dir(), "settings.json")
  if (!file.exists(settings_path)) {
    jsonlite::write_json(default_settings(), settings_path, auto_unbox = TRUE, pretty = TRUE)
  }
  invisible(TRUE)
}

ensure_device_storage <- function() {
  dev <- device_dir()
  if (!dir.exists(dev)) {
    dir.create(dev, recursive = TRUE)
  }
  for (name in c("portfolio", "watchlist")) {
    path <- store_paths()[[name]]
    if (!file.exists(path)) {
      readr::write_csv(as.data.frame(setNames(rep(list(character()), length(store_schema(name))), store_schema(name))), path)
    }
  }
}

read_store <- function(name) {
  path <- store_paths()[[name]]
  if (!file.exists(path)) {
    if (name %in% c("portfolio", "watchlist")) {
      ensure_device_storage()
    } else {
      initialize_storage()
    }
  }
  rows <- suppressMessages(readr::read_csv(path, col_types = readr::cols(.default = readr::col_character()), show_col_types = FALSE))
  missing_cols <- setdiff(store_schema(name), names(rows))
  for (col in missing_cols) {
    rows[[col]] <- character(nrow(rows))
  }
  rows[, store_schema(name), drop = FALSE]
}

write_store <- function(name, rows) {
  if (name %in% c("portfolio", "watchlist")) {
    ensure_device_storage()
  }
  schema <- store_schema(name)
  missing_cols <- setdiff(schema, names(rows))
  for (col in missing_cols) {
    rows[[col]] <- character(nrow(rows))
  }
  readr::write_csv(rows[, schema, drop = FALSE], store_paths()[[name]], na = "")
  invisible(rows)
}

read_settings <- function() {
  path <- file.path(data_dir(), "settings.json")
  if (!file.exists(path)) {
    initialize_storage()
  }
  settings <- jsonlite::read_json(path, simplifyVector = TRUE)
  utils::modifyList(default_settings(), settings)
}

write_settings <- function(settings) {
  jsonlite::write_json(settings, file.path(data_dir(), "settings.json"), auto_unbox = TRUE, pretty = TRUE)
  invisible(settings)
}

append_provider_run <- function(provider, feature, scope, symbols_checked, rows_seen = 0, rows_saved = 0, rows_skipped = 0, failures = "", status = "ok", message = "") {
  now <- format(Sys.time(), "%Y-%m-%d %H:%M:%S")
  row <- tibble::tibble(
    run_id = paste0(format(Sys.time(), "%Y%m%d%H%M%S"), "-", sample(100000:999999, 1)),
    started_at = now,
    finished_at = now,
    provider = provider,
    feature = feature,
    scope = scope,
    symbols_checked = as.character(symbols_checked),
    rows_seen = as.character(rows_seen),
    rows_saved = as.character(rows_saved),
    rows_skipped = as.character(rows_skipped),
    failures = sanitize_provider_message(failures),
    status = status,
    message = sanitize_provider_message(message)
  )
  write_store("provider_runs", dplyr::bind_rows(read_store("provider_runs"), row))
}

tracked_symbols <- function(scope = c("portfolio", "watchlist", "all")) {
  scope <- match.arg(scope)
  if (scope == "portfolio") {
    return(read_store("portfolio")$symbol)
  }
  if (scope == "watchlist") {
    return(read_store("watchlist")$symbol)
  }
  unique(c(read_store("portfolio")$symbol, read_store("watchlist")$symbol))
}

upsert_symbol_rows <- function(store, symbols, notes = "") {
  symbols <- normalize_tickers(symbols)
  if (!length(symbols)) {
    return(read_store(store))
  }
  existing <- read_store(store)
  now <- format(Sys.time(), "%Y-%m-%d %H:%M:%S")
  additions <- purrr::map_dfr(symbols, function(symbol) {
    resolved <- resolve_company(symbol)
    tibble::tibble(
      symbol = symbol,
      company_name = resolved$company_name,
      asset_type = resolved$asset_type,
      exchange = resolved$exchange,
      cik = resolved$cik,
      notes = notes %||% "",
      added_at = now,
      updated_at = now
    )
  })
  combined <- dplyr::bind_rows(existing, additions) |>
    dplyr::group_by(.data$symbol) |>
    dplyr::slice_tail(n = 1) |>
    dplyr::ungroup() |>
    dplyr::arrange(.data$symbol)
  write_store(store, combined)
}

delete_symbol_row <- function(store, symbol) {
  symbol <- normalize_tickers(symbol)
  if (!length(symbol)) {
    return(invisible(FALSE))
  }
  rows <- read_store(store)
  write_store(store, rows[!rows$symbol %in% symbol, , drop = FALSE])
  invisible(TRUE)
}

clear_symbol_store <- function(store) {
  write_store(store, as.data.frame(setNames(rep(list(character()), length(store_schema(store))), store_schema(store))))
}

`%||%` <- function(x, y) {
  if (is.null(x) || length(x) == 0) {
    return(y)
  }
  if (is.atomic(x) && length(x) == 1 && is.na(x)) {
    return(y)
  }
  x
}

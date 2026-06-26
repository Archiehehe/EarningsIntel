page_ticker_detail_ui <- function(symbol) {
  detail <- get_ticker_detail(symbol)
  div(
    class = "ticker-detail-shell",
    div(
      class = "ticker-detail-actions",
      div(class = "eyebrow", "TICKER DETAIL"),
      div(
        class = "button-row",
        actionButton("detail_refresh_ticker", "Refresh ticker data", class = "ghost-button", `data-loading` = "true"),
        actionButton("detail_refresh_forecast", "Refresh analyst forecast", class = "ghost-button", `data-loading` = "true"),
        actionButton("close_ticker_detail", "New Search", class = "ghost-button")
      )
    ),
    div(
      class = "ticker-detail-grid",
      section_card(
        "Ticker Detail",
        "Earnings, upcoming events, and post-event reaction windows.",
        h1(detail$symbol),
        div(class = "subtitle-line", fmt_missing(detail$company_name)),
        metric_grid(
          metric_card("Valid Events", detail$metrics$valid_events, "blue"),
          metric_card("Upcoming", detail$metrics$upcoming, "cyan"),
          metric_card("Reported", detail$metrics$reported, "green"),
          metric_card("Insiders", detail$metrics$insiders, "purple"),
          metric_card("Consensus PT", detail$metrics$consensus_pt, "orange"),
          metric_card("Latest EPS", detail$metrics$latest_eps, "pink")
        )
      ),
      section_card(
        paste(detail$symbol, "chart"),
        "Market Snapshot",
        tradingview_embed(detail$symbol, detail$exchange)
      )
    ),
    section_card("Next upcoming earning", "Next known upcoming earnings date with source confidence shown.", render_dt(detail$upcoming, 1)),
    section_card("Analyst Forecast", "Price targets and ratings from consensus data.",
      metric_grid(
        metric_card("Avg Consensus PT", detail$forecast_metrics$consensus_price, "orange"),
        metric_card("Upside %", detail$forecast_metrics$upside_pct, "green"),
        metric_card("Rating", detail$forecast_metrics$rating, "cyan")
      ),
      render_dt(detail$forecast, 1),
      external_source_embed(marketbeat_forecast_url(detail$symbol, detail$exchange), "Open analyst forecast")),
    section_card(
      "AI Analysis",
      "AI-style stock analysis source for the selected ticker.",
      external_source_embed(tipranks_ai_analysis_url(detail$symbol), "Open AI analysis")
    ),
    section_card("Earnings", "Reported earnings with estimates, actual EPS, and post-event reactions where available.", render_dt(detail$reported, 12)),
    section_card(
      "Insider Activity",
      "Insider transactions from public sources.",
      if (nrow(detail$insiders)) render_dt(detail$insiders, 8) else empty_state("Insider data unavailable or not yet synced.", "Refresh insider activity from the Insiders page."),
      actionButton("detail_view_insiders", "View details", class = "btn-primary")
    )
  )
}

external_source_embed <- function(url, label = "Open source") {
  if (!nzchar(url %||% "")) return(empty_state("Source unavailable", "No external source is available for this symbol."))
  div(
    class = "external-source",
    tags$a(href = url, target = "_blank", rel = "noopener noreferrer", class = "ghost-button btn", label),
    tags$iframe(class = "external-frame", src = url, loading = "lazy", title = label)
  )
}

tipranks_ai_analysis_url <- function(symbol) {
  symbol <- normalize_tickers(symbol)
  if (!length(symbol)) return("")
  paste0("https://www.tipranks.com/stocks/", tolower(symbol[[1]]), "/stock-analysis")
}

tradingview_embed <- function(symbol, exchange = "") {
  symbol <- normalize_tickers(symbol)
  if (!length(symbol)) {
    return(empty_state("Chart unavailable", "No symbol selected."))
  }
  tv_symbol <- tradingview_symbol(symbol[[1]], exchange)
  url_symbol <- utils::URLencode(tv_symbol, reserved = TRUE)
  tags$iframe(
    class = "tv-frame",
    src = paste0("https://s.tradingview.com/widgetembed/?symbol=", url_symbol, "&interval=D&theme=dark&style=1"),
    title = paste(symbol[[1]], "TradingView chart"),
    loading = "lazy"
  )
}

tradingview_symbol <- function(symbol, exchange = "") {
  symbol <- normalize_tickers(symbol)
  if (!length(symbol)) return("")
  paste0(tradingview_exchange_prefix(symbol[[1]], exchange), ":", symbol[[1]])
}

tradingview_exchange_prefix <- function(symbol, exchange = "") {
  symbol <- normalize_tickers(symbol)
  if (!length(symbol)) return("NASDAQ")
  symbol <- symbol[[1]]
  exchange <- toupper(trimws(exchange %||% ""))
  exchange <- gsub("[^A-Z0-9 ]+", " ", exchange)
  exchange <- gsub("\\s+", " ", exchange)

  if (exchange %in% c("NASDAQ", "Q", "G", "S")) return("NASDAQ")
  if (exchange %in% c("NYSE", "N", "NEW YORK STOCK EXCHANGE")) return("NYSE")
  if (exchange %in% c("AMEX", "A", "NYSE AMERICAN", "NYSE MKT")) return("AMEX")
  if (exchange %in% c("NYSE ARCA", "ARCA", "P")) return("AMEX")
  if (exchange %in% c("OTC", "OTCQX", "OTCQB", "PINK")) return("OTC")

  overrides <- tradingview_exchange_overrides()
  if (symbol %in% names(overrides)) overrides[[symbol]] else "NASDAQ"
}

tradingview_exchange_overrides <- function() {
  c(
    "APO" = "NYSE", "ARES" = "NYSE", "AXP" = "NYSE", "BA" = "NYSE",
    "BABA" = "NYSE", "BAC" = "NYSE", "BAM" = "NYSE", "BMY" = "NYSE",
    "BUD" = "NYSE", "BX" = "NYSE", "C" = "NYSE", "CAT" = "NYSE",
    "CRM" = "NYSE", "CVX" = "NYSE", "DHR" = "NYSE", "DIS" = "NYSE",
    "ELV" = "NYSE", "ETN" = "NYSE", "GE" = "NYSE", "GME" = "NYSE",
    "GS" = "NYSE", "HD" = "NYSE", "HON" = "NASDAQ", "JPM" = "NYSE",
    "JNJ" = "NYSE", "KO" = "NYSE", "LLY" = "NYSE", "MA" = "NYSE",
    "MCD" = "NYSE", "MRK" = "NYSE", "NVO" = "NYSE", "ORCL" = "NYSE",
    "PG" = "NYSE", "RIO" = "NYSE", "SAP" = "NYSE", "SE" = "NYSE",
    "SHEL" = "NYSE", "SONY" = "NYSE", "SPOT" = "NYSE", "T" = "NYSE",
    "TM" = "NYSE", "TMO" = "NYSE", "TSM" = "NYSE", "UBER" = "NYSE",
    "UL" = "NYSE", "UNH" = "NYSE", "UNP" = "NYSE", "UPS" = "NYSE",
    "V" = "NYSE", "VZ" = "NYSE", "WFC" = "NYSE", "WMT" = "NYSE",
    "XOM" = "NYSE"
  )
}

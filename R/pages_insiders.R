page_insiders_ui <- function() {
  bslib::nav_panel("Insiders", page_insiders_content())
}

page_insiders_content <- function() {
  tagList(
    hero_section(
      "INSIDER ACTIVITY",
      "Insider transactions tracking",
      "View insider buying and selling activity across your tracked symbols from multiple public sources."
    ),
    tabsetPanel(
      id = "insider_tabs",
      tabPanel(
        "Single Ticker",
        section_card(
          "Load ticker",
          NULL,
          div(
            class = "toolbar-inline",
            textInput("single_insider_symbol", "Ticker", placeholder = "MU"),
            actionButton("single_insider_load", "Load from cache"),
            actionButton("single_insider_refresh", "Refresh insider data", class = "btn-primary", `data-loading` = "true")
          ),
          uiOutput("single_insider_notice")
        ),
        uiOutput("single_insider_metrics"),
        section_card("Summary", NULL, DTOutput("single_insider_summary")),
        section_card("Transactions", NULL, DTOutput("single_insider_transactions")),
        uiOutput("single_insider_source")
      ),
      tabPanel(
        "Portfolio / Watchlist",
        div(
          class = "toolbar-card",
          scope_toggle("insider_scope", selected = "portfolio", include_all = TRUE),
          radioButtons("insider_filter", NULL, choices = c("All" = "all", "Buys" = "buys", "Sells" = "sells", "Open-market only" = "open_market"), selected = "all", inline = TRUE),
          radioButtons("insider_period", "Period", choices = c("30d" = 30, "90d" = 90, "180d" = 180, "12m" = 365), selected = 90, inline = TRUE),
          actionButton("insider_scope_refresh", "Refresh scope", class = "btn-primary", `data-loading` = "true")
        ),
        uiOutput("scope_insider_notice"),
        uiOutput("scope_insider_metrics"),
        section_card("Transactions", NULL, DTOutput("scope_insider_transactions")),
        section_card(
          "GuruFocus Insider Summary",
          "Portfolio-wide public insider activity source.",
          external_source_embed("https://www.gurufocus.com/insider/summary", "Open GuruFocus summary")
        )
      )
    )
  )
}

page_insiders_server <- function(input, output, session, app_refresh, touch_app) {
  single_symbol <- reactiveVal("")

  observeEvent(input$single_insider_load, {
    parsed <- normalize_tickers(input$single_insider_symbol)
    if (length(parsed)) single_symbol(parsed[[1]])
  })

  observeEvent(input$single_insider_refresh, {
    on.exit(session$sendCustomMessage("restoreButton", list(id = "single_insider_refresh", label = "Refresh SEC filings")))
    parsed <- normalize_tickers(input$single_insider_symbol)
    if (length(parsed)) {
      single_symbol(parsed[[1]])
      result <- withProgress(message = paste0("Refreshing insiders for ", parsed[[1]]), value = 0, {
        progress_fn <- function(val, msg) setProgress(value = val, detail = msg)
        refresh_insiders_symbols(parsed[[1]], "single", progress_fn = progress_fn)
      })
      output$single_insider_notice <- renderUI(refresh_notice(result))
      touch_app()
    }
  })

  observeEvent(input$insider_scope_refresh, {
    on.exit(session$sendCustomMessage("restoreButton", list(id = "insider_scope_refresh", label = "Refresh scope")))
    scope <- input$insider_scope %||% "portfolio"
    result <- withProgress(message = paste0("Refreshing insiders (", scope, ")"), value = 0, {
      progress_fn <- function(val, msg) setProgress(value = val, detail = msg)
      refresh_insiders_scope(scope, progress_fn = progress_fn)
    })
    output$scope_insider_notice <- renderUI(refresh_notice(result))
    touch_app()
  })

  output$single_insider_metrics <- renderUI({
    app_refresh()
    metrics <- insider_metrics_for_symbol(single_symbol())
    metric_grid(
      metric_card("3M Bought", metrics$bought_3m, "green"),
      metric_card("3M Sold", metrics$sold_3m, "pink"),
      metric_card("3M Net", metrics$net_3m, "cyan"),
      metric_card("12M Net", metrics$net_12m, "blue"),
      metric_card("Open-Market Buys", metrics$open_market_buys, "green"),
      metric_card("Open-Market Sells", metrics$open_market_sells, "orange"),
      metric_card("Latest Filing", metrics$latest_filing, "purple")
    )
  })

  output$single_insider_summary <- renderDT({
    app_refresh()
    render_dt(insider_summary_table(single_symbol()), 6)
  }, server = FALSE)

  output$single_insider_transactions <- renderDT({
    app_refresh()
    render_dt(insider_transactions_for_symbol(single_symbol()), 10)
  }, server = FALSE)

  output$single_insider_source <- renderUI({
    symbol <- single_symbol()
    if (!nzchar(symbol %||% "")) return(NULL)
    section_card(
      "Nasdaq Insider Activity",
      "Single-ticker public insider activity source.",
      external_source_embed(nasdaq_insider_activity_url(symbol), "Open Nasdaq insider activity")
    )
  })

  output$scope_insider_metrics <- renderUI({
    app_refresh()
    metrics <- insider_scope_metrics(input$insider_scope %||% "portfolio", input$insider_period %||% 90)
    metric_grid(
      metric_card("Tracked Symbols", metrics$tracked_symbols, "blue"),
      metric_card("Latest Filing", metrics$latest_filing, "purple"),
      metric_card("Open-Market Buys", metrics$open_market_buys, "green"),
      metric_card("Open-Market Sells", metrics$open_market_sells, "orange"),
      metric_card("Net Shares", metrics$net_shares, "cyan"),
      metric_card("Total Value", metrics$total_value, "pink")
    )
  })

  output$scope_insider_transactions <- renderDT({
    app_refresh()
    render_dt(insider_transactions_table(input$insider_scope %||% "portfolio", input$insider_period %||% 90, input$insider_filter %||% "all"), 12)
  }, server = FALSE)
}

nasdaq_insider_activity_url <- function(symbol) {
  symbol <- normalize_tickers(symbol)
  if (!length(symbol)) return("")
  paste0("https://www.nasdaq.com/market-activity/stocks/", tolower(symbol[[1]]), "/insider-activity")
}

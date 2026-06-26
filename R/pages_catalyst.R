page_catalyst_ui <- function() {
  bslib::nav_panel("Catalyst", page_catalyst_content())
}

page_catalyst_content <- function() {
  tagList(
    hero_section(
      "CATALYST NEWS",
      "News feed across your tracked names",
      "Latest headlines and catalysts for your portfolio and watchlist symbols."
    ),
    div(
      class = "toolbar-card",
      scope_toggle("catalyst_scope", selected = "portfolio", include_all = TRUE),
      actionButton("catalyst_refresh_news", "Refresh news", class = "btn-primary", `data-loading` = "true")
    ),
    uiOutput("catalyst_metrics"),
    uiOutput("catalyst_run_notice"),
    section_card("News Feed", "News feed will appear here after refresh.", DTOutput("catalyst_news_feed"))
  )
}

page_catalyst_server <- function(input, output, session, app_refresh, touch_app) {
  observeEvent(input$catalyst_refresh_news, {
    on.exit(session$sendCustomMessage("restoreButton", list(id = "catalyst_refresh_news", label = "Refresh news")))
    scope <- input$catalyst_scope %||% "portfolio"
    result <- withProgress(message = paste0("Refreshing catalyst news (", scope, ")"), value = 0, {
      progress_fn <- function(val, msg) setProgress(value = val, detail = msg)
      refresh_news_scope(scope, progress_fn = progress_fn)
    })
    output$catalyst_run_notice <- renderUI(refresh_notice(result))
    touch_app()
  })

  output$catalyst_metrics <- renderUI({
    app_refresh()
    metrics <- catalyst_metrics(input$catalyst_scope %||% "portfolio")
    metric_grid(
      metric_card("Tracked Symbols", metrics$tracked_symbols, "blue"),
      metric_card("News Items", metrics$news_items, "cyan"),
      metric_card("Symbols with News", metrics$unique_news_symbols, "green")
    )
  })

  output$catalyst_news_feed <- renderDT({
    app_refresh()
    render_dt(news_feed_table(input$catalyst_scope %||% "portfolio", 30), 15)
  }, server = FALSE)
}

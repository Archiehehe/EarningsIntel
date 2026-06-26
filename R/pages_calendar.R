page_calendar_ui <- function() {
  bslib::nav_panel("Earnings Calendar", page_calendar_content())
}

page_calendar_content <- function() {
  tagList(
    uiOutput("calendar_hero"),
    div(
      class = "toolbar-card",
      scope_toggle("calendar_scope", selected = "portfolio", include_all = TRUE),
      actionButton("calendar_refresh", "Refresh earnings + reactions", class = "btn-primary", `data-loading` = "true")
    ),
    uiOutput("calendar_metrics"),
    uiOutput("calendar_run_notice"),
    section_card("Upcoming earnings", "Next known upcoming earnings date per selected scope symbol, with source confidence shown.", DTOutput("calendar_upcoming")),
    section_card("Latest reported", "Latest reported earnings events with reactions where available.", DTOutput("calendar_reported"))
  )
}

page_calendar_server <- function(input, output, session, app_refresh, touch_app) {
  output$calendar_hero <- renderUI({
    scope <- input$calendar_scope %||% "portfolio"
    label <- switch(scope, portfolio = "PORTFOLIO CALENDAR", watchlist = "WATCHLIST CALENDAR", all = "ALL CALENDAR")
    title <- switch(scope, portfolio = "Earnings across your portfolio", watchlist = "Earnings across your watchlist", all = "Earnings across all tracked symbols")
    hero_section(label, title, "Upcoming and recently reported earnings with source confidence shown.")
  })

  observeEvent(input$calendar_refresh, {
    on.exit(session$sendCustomMessage("restoreButton", list(id = "calendar_refresh", label = "Refresh earnings + reactions")))
    scope <- input$calendar_scope %||% "portfolio"
    withProgress(message = paste0("Refreshing calendar (", scope, ")"), value = 0, {
      progress_fn <- function(val, msg) {
        setProgress(value = val, detail = msg)
      }
      result <- refresh_earnings_scope(scope, progress_fn = progress_fn)
      output$calendar_run_notice <- renderUI(refresh_notice(result))
      touch_app()
    })
  })

  output$calendar_metrics <- renderUI({
    app_refresh()
    summary <- calendar_summary(input$calendar_scope %||% "portfolio")
    metric_grid(
      metric_card("Upcoming", summary$upcoming, "blue"),
      metric_card("Latest Reported", summary$reported, "green"),
      metric_card("Next 14 Days", summary$next_14, "cyan")
    )
  })

  output$calendar_upcoming <- DT::renderDT({
    app_refresh()
    render_dt(calendar_upcoming_table(input$calendar_scope %||% "portfolio"), 12)
  }, server = FALSE)

  output$calendar_reported <- DT::renderDT({
    app_refresh()
    render_dt(calendar_reported_table(input$calendar_scope %||% "portfolio"), 12)
  }, server = FALSE)
}

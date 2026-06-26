page_home_ui <- function() {
  bslib::nav_panel("Dashboard", page_home_content())
}

page_home_content <- function() {
  tagList(
    hero_section(
      "EARNINGS INTEL",
      "Earnings intelligence command center",
      "Track your portfolio and watchlist through earnings events, post-earnings moves, insider activity, analyst forecasts, and catalyst news from one focused workspace."
    ),
    div(
      class = "gateway-grid",
      gateway_card("Portfolio & Watchlist", "Add, clear, and manage the symbols that drive every other page.", "Manage symbols", "home_go_lists", "cyan"),
      gateway_card("Earnings Calendar", "Refresh upcoming dates, reported EPS, and post-event price reactions.", "Open calendar", "home_go_calendar", "green"),
      gateway_card("Insiders", "Pull public insider buying and selling activity for one ticker or a scope.", "Open insiders", "home_go_insiders", "purple"),
      gateway_card("Catalyst News", "Refresh filing, press-release, market-news, and company-news feeds.", "Open catalyst", "home_go_catalyst", "orange"),
      gateway_card("Ticker Research", "Open a drill-down view with earnings history, forecasts, chart, and insiders.", "Research ticker", "home_go_research", "blue")
    ),
    div(
      class = "dashboard-overview",
      uiOutput("home_metrics")
    ),
    div(
      class = "dashboard-grid dashboard-grid-compact home-helper-grid",
      section_card(
        "Refresh Workflow",
        NULL,
        div(
          class = "explain-list",
          div(strong("1"), span("Add symbols once in Portfolio & Watchlist.")),
          div(strong("2"), span("Refresh earnings/reactions from Earnings Calendar.")),
          div(strong("3"), span("Refresh insiders, catalyst news, and analyst forecasts from their own pages."))
        )
      ),
      section_card(
        "Workspace Coverage",
        "Current cached data available for your tracked symbols.",
        uiOutput("home_earnings_snapshot")
      ),
      section_card(
        "Go Directly",
        "Jump to the page for the task you want to run.",
        div(
          class = "home-action-stack",
          actionButton("home_action_calendar", "Refresh earnings data", class = "ghost-button"),
          actionButton("home_action_insiders", "Refresh insider activity", class = "ghost-button"),
          actionButton("home_action_catalyst", "Refresh catalyst news", class = "ghost-button"),
          actionButton("home_action_research", "Research a ticker", class = "ghost-button")
        )
      )
    )
  )
}

page_home_server <- function(input, output, session, app_refresh) {
  observeEvent(input$home_go_lists, {
    updateNavbarPage(session, "main_nav", selected = "Portfolio & Watchlist")
  })

  observeEvent(input$home_go_calendar, {
    updateNavbarPage(session, "main_nav", selected = "Earnings Calendar")
  })

  observeEvent(input$home_go_insiders, {
    updateNavbarPage(session, "main_nav", selected = "Insiders")
  })

  observeEvent(input$home_go_catalyst, {
    updateNavbarPage(session, "main_nav", selected = "Catalyst")
  })

  observeEvent(input$home_go_research, {
    updateNavbarPage(session, "main_nav", selected = "Research")
  })

  observeEvent(input$home_action_calendar, {
    updateNavbarPage(session, "main_nav", selected = "Earnings Calendar")
  })

  observeEvent(input$home_action_insiders, {
    updateNavbarPage(session, "main_nav", selected = "Insiders")
  })

  observeEvent(input$home_action_catalyst, {
    updateNavbarPage(session, "main_nav", selected = "Catalyst")
  })

  observeEvent(input$home_action_research, {
    updateNavbarPage(session, "main_nav", selected = "Research")
  })

  output$home_metrics <- renderUI({
    app_refresh()
    summary <- coverage_summary("all")
    metric_grid(
      metric_card("Tracked Symbols", summary$tracked_symbols, "cyan"),
      metric_card("Upcoming Next 90 Days", summary$upcoming_90, "blue"),
      metric_card("Recently Reported", summary$reported_90, "green"),
      metric_card("Insider Rows", summary$insider_rows, "purple"),
      metric_card("Analyst Forecasts", nrow(read_store("analyst_forecasts")), "orange"),
      metric_card("Catalyst News", nrow(read_store("news_items")), "pink")
    )
  })

  output$home_earnings_snapshot <- renderUI({
    app_refresh()
    summary <- coverage_summary("all")
    forecasts <- nrow(read_store("analyst_forecasts"))
    div(
      class = "snapshot-list",
      div(span("Upcoming earnings"), strong(summary$upcoming_90)),
      div(span("Recently reported"), strong(summary$reported_90)),
      div(span("Tracked symbols"), strong(summary$tracked_symbols)),
      div(span("Analyst forecasts"), strong(forecasts)),
      div(span("Catalyst headlines"), strong(nrow(read_store("news_items"))))
    )
  })
}

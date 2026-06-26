page_settings_content <- function() {
  tagList(
    hero_section(
      "PREFERENCES",
      "Workspace preferences",
      "Tune the calendar windows and ticker detail depth for your workflow."
    ),
    div(
      class = "two-column",
      section_card(
        "Display windows",
        NULL,
        numericInput("setting_upcoming_days", "Calendar upcoming days", value = 90, min = 1, max = 365),
        numericInput("setting_reported_days", "Calendar reported days", value = 90, min = 1, max = 365),
        numericInput("setting_history_quarters", "Ticker history quarters", value = 12, min = 1, max = 40),
        textInput("setting_sec_user_agent", "SEC filing contact", value = default_settings()$sec_user_agent),
        actionButton("settings_save", "Save settings", class = "btn-primary"),
        uiOutput("settings_notice")
      ),
      section_card(
        "Workspace notes",
        NULL,
        div(
          class = "snapshot-list",
          div(span("Missing values"), strong(dash())),
          div(span("Projected earnings"), strong("Verify")),
          div(span("Ticker detail"), strong("Open from pills"))
        )
      )
    )
  )
}

page_settings_ui <- function() {
  bslib::nav_panel("Preferences", page_settings_content())
}

page_settings_server <- function(input, output, session, touch_app) {
  observe({
    settings <- read_settings()
    updateNumericInput(session, "setting_upcoming_days", value = settings$calendar_upcoming_days)
    updateNumericInput(session, "setting_reported_days", value = settings$calendar_reported_days)
    updateNumericInput(session, "setting_history_quarters", value = settings$ticker_history_quarters)
    updateTextInput(session, "setting_sec_user_agent", value = settings$sec_user_agent)
  }) |> bindEvent(TRUE, once = TRUE)

  observeEvent(input$settings_save, {
    settings <- read_settings()
    settings$calendar_upcoming_days <- input$setting_upcoming_days
    settings$calendar_reported_days <- input$setting_reported_days
    settings$ticker_history_quarters <- input$setting_history_quarters
    settings$sec_user_agent <- input$setting_sec_user_agent
    write_settings(settings)
    output$settings_notice <- renderUI(refresh_notice(list(status = "ok", title = "Saved.", message = "Settings updated in data/settings.json.")))
    touch_app()
  })

  output$settings_providers <- renderDT({
    rows <- tibble::tibble(
      Provider = optional_api_keys(),
      Status = ifelse(optional_api_keys() %in% configured_optional_apis(), "Configured", "Disabled"),
      Required = "No"
    )
    render_dt(rows, 10)
  })
}

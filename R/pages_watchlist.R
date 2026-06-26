page_watchlist_content <- function() {
  tagList(
    hero_section(
      "WATCHLIST",
      "Watchlist symbols",
      "Track symbols you want to monitor for insider activity and earnings."
    ),
    div(
      class = "two-column",
      section_card(
        "Add symbol",
        NULL,
        textAreaInput("watchlist_tickers", "Symbol(s)", rows = 5, placeholder = "AMD ASML TSM"),
        textInput("watchlist_notes", "Notes", placeholder = "Optional note"),
        div(
          class = "button-row",
          actionButton("watchlist_add", "Add to watchlist", class = "btn-primary", `data-loading` = "true"),
          actionButton("watchlist_clear", "Clear watchlist", class = "btn-danger")
        ),
        uiOutput("watchlist_run_notice")
      ),
      section_card(
        uiOutput("watchlist_table_title"),
        NULL,
        DTOutput("watchlist_table")
      )
    )
  )
}

page_watchlist_ui <- function() {
  bslib::nav_panel("Watchlist", page_watchlist_content())
}

page_watchlist_server <- function(input, output, session, app_refresh, touch_app) {
  observeEvent(input$watchlist_add, {
    on.exit(session$sendCustomMessage("restoreButton", list(id = "watchlist_add", label = "Add to watchlist")))
    symbols <- normalize_tickers(input$watchlist_tickers)
    if (!length(symbols)) {
      output$watchlist_run_notice <- renderUI(refresh_notice(list(status = "warn", title = "No valid symbols.", message = "Paste at least one ticker symbol.")))
      return()
    }
    withProgress(message = "Adding watchlist symbols", value = 0, {
      setProgress(0.25, detail = "Resolving names")
      upsert_symbol_rows("watchlist", symbols, notes = input$watchlist_notes)
      setProgress(1, detail = "Watchlist updated")
    })
    updateTextAreaInput(session, "watchlist_tickers", value = "")
    updateTextInput(session, "watchlist_notes", value = "")
    output$watchlist_run_notice <- renderUI(refresh_notice(list(status = "ok", title = "Symbols added.", message = glue::glue("{length(symbols)} symbol(s) added to watchlist."))))
    touch_app()
  })

  observeEvent(input$delete_watchlist_symbol, {
    delete_symbol_row("watchlist", input$delete_watchlist_symbol)
    touch_app()
  })

  observeEvent(input$watchlist_clear, {
    clear_symbol_store("watchlist")
    output$watchlist_run_notice <- renderUI(refresh_notice(list(status = "ok", title = "Watchlist cleared.", message = "All symbols removed from watchlist.")))
    touch_app()
  })

  output$watchlist_table_title <- renderUI({
    app_refresh()
    h3(glue::glue("{nrow(read_store('watchlist'))} symbols tracked"))
  })

  output$watchlist_table <- renderDT({
    app_refresh()
    render_dt(watchlist_workspace_table(), 12)
  }, server = FALSE)
}

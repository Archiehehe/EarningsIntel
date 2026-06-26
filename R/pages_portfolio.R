page_portfolio_content <- function() {
  tagList(
    hero_section(
      "PORTFOLIO",
      "Portfolio positions",
      "Paste one ticker, many tickers, or a whole portfolio list separated by spaces, commas, tabs, or new lines."
    ),
    div(
      class = "two-column",
      section_card(
        "Add positions",
        NULL,
        textAreaInput("portfolio_tickers", "Tickers", rows = 5, placeholder = "MU NVDA MSFT"),
        div(
          class = "button-row",
          actionButton("portfolio_add", "Add to portfolio", class = "btn-primary", `data-loading` = "true"),
          actionButton("portfolio_clear", "Clear portfolio", class = "btn-danger")
        ),
        uiOutput("portfolio_run_notice")
      ),
      section_card(
        uiOutput("portfolio_table_title"),
        NULL,
        DTOutput("portfolio_table")
      )
    )
  )
}

page_portfolio_ui <- function() {
  bslib::nav_panel("Portfolio", page_portfolio_content())
}

page_portfolio_server <- function(input, output, session, app_refresh, touch_app) {
  observeEvent(input$portfolio_add, {
    on.exit(session$sendCustomMessage("restoreButton", list(id = "portfolio_add", label = "Add to portfolio")))
    symbols <- normalize_tickers(input$portfolio_tickers)
    if (!length(symbols)) {
      output$portfolio_run_notice <- renderUI(refresh_notice(list(status = "warn", title = "No valid symbols.", message = "Paste at least one ticker symbol.")))
      return()
    }
    withProgress(message = "Adding portfolio symbols", value = 0, {
      setProgress(0.25, detail = "Resolving names")
      upsert_symbol_rows("portfolio", symbols)
      setProgress(1, detail = "Portfolio updated")
    })
    updateTextAreaInput(session, "portfolio_tickers", value = "")
    output$portfolio_run_notice <- renderUI(refresh_notice(list(status = "ok", title = "Symbols added.", message = glue::glue("{length(symbols)} symbol(s) added to portfolio."))))
    touch_app()
  })

  observeEvent(input$delete_portfolio_symbol, {
    delete_symbol_row("portfolio", input$delete_portfolio_symbol)
    touch_app()
  })

  observeEvent(input$portfolio_clear, {
    clear_symbol_store("portfolio")
    output$portfolio_run_notice <- renderUI(refresh_notice(list(status = "ok", title = "Portfolio cleared.", message = "All symbols removed from portfolio.")))
    touch_app()
  })

  output$portfolio_table_title <- renderUI({
    app_refresh()
    h3(glue::glue("{nrow(read_store('portfolio'))} positions tracked"))
  })

  output$portfolio_table <- renderDT({
    app_refresh()
    render_dt(portfolio_workspace_table(), 12)
  }, server = FALSE)
}

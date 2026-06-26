Sys.setenv(
  SASS_CACHE = file.path(tempdir(), "sass-cache"),
  R_USER_CACHE_DIR = file.path(tempdir(), "r-cache")
)

shinyOptions(frame_options = "allow")

library(shiny)
library(bslib)
library(DT)
library(httr2)
library(rvest)
library(dplyr)
library(tidyr)
library(purrr)
library(stringr)
library(lubridate)
library(readr)
library(jsonlite)
library(htmltools)
library(shinycssloaders)
library(scales)
library(glue)

source_files <- list.files("R", pattern = "\\.R$", recursive = TRUE, full.names = TRUE)
for (file in source_files) {
  source(file, local = FALSE)
}

initialize_storage()

app_ui <- bslib::page_navbar(
  id = "main_nav",
  title = div(class = "app-brand", span(class = "brand-mark", "EI"), span("Earnings Intel")),
  theme = app_theme(),
  header = tagList(
    tags$head(
      tags$title("Earnings Intel"),
      tags$link(rel = "stylesheet", type = "text/css", href = "app.css"),
      tags$script(HTML("
        (function() {
          var uuid = localStorage.getItem('ei_device_id');
          if (!uuid) {
            try { uuid = crypto.randomUUID(); } catch(e) { uuid = 'd' + Date.now() + Math.random(); }
            localStorage.setItem('ei_device_id', uuid);
          }
          Shiny.setInputValue('device_id', uuid, {priority: 'event'});
        })();

        $(document).on('click', '.ticker-pill', function(e) {
          e.preventDefault();
          Shiny.setInputValue('ticker_pill_clicked', this.dataset.symbol, {priority: 'event'});
        });
        $(document).on('click', '.delete-portfolio', function(e) {
          e.preventDefault();
          this.disabled = true;
          this.textContent = 'Deleting...';
          Shiny.setInputValue('delete_portfolio_symbol', this.dataset.symbol, {priority: 'event'});
        });
        $(document).on('click', '.delete-watchlist', function(e) {
          e.preventDefault();
          this.disabled = true;
          this.textContent = 'Deleting...';
          Shiny.setInputValue('delete_watchlist_symbol', this.dataset.symbol, {priority: 'event'});
        });
        Shiny.addCustomMessageHandler('restoreButton', function(msg) {
          var el = document.getElementById(msg.id);
          if (el) { el.disabled = false; el.innerHTML = msg.label; }
        });
        document.addEventListener('click', function(e) {
          var b = e.target.closest('[data-loading]');
          if (b && !b.disabled) {
            b.disabled = true;
            b.innerHTML = '<span class=\"button-loading-label\">Working\u2026</span><span class=\"button-loading-bar\"></span>';
          }
        });

        $(document).on('keypress', '#research_ticker', function(e) {
          if (e.which == 13) { $('#research_go').click(); }
        });

        $(window).on('popstate', function() {
          var params = new URLSearchParams(window.location.search);
          Shiny.setInputValue('nav_pop', params.get('page') || '', {priority: 'event'});
        });
      "))
    )
  ),
  bslib::nav_panel("Dashboard", page_home_content()),
  page_lists_nav(),
  bslib::nav_panel("Earnings Calendar", page_calendar_content()),
  bslib::nav_panel("Insiders", page_insiders_content()),
  bslib::nav_panel("Catalyst", page_catalyst_content()),
  bslib::nav_panel("Research", page_research_content())
)

server <- function(input, output, session) {
  app_refresh <- reactiveVal(Sys.time())
  selected_ticker <- reactiveVal(NULL)

  touch_app <- function() {
    app_refresh(Sys.time())
  }

  observeEvent(input$device_id, {
    ensure_device_storage()
    touch_app()
  }, ignoreInit = FALSE)

  observeEvent(input$main_nav, {
    if (input$main_nav == "Research" && !is.null(selected_ticker()) && nzchar(selected_ticker())) {
      return()
    }
    tab_map <- c(
      "Dashboard" = "/",
      "Research" = "/research",
      "Portfolio & Watchlist" = "/lists",
      "Earnings Calendar" = "/calendar",
      "Insiders" = "/insiders",
      "Catalyst" = "/catalyst"
    )
    route <- tab_map[[input$main_nav]]
    if (!is.null(route)) {
      session$updateQueryString(paste0("?page=", route), mode = "push")
    }
  }, ignoreInit = TRUE)

  observeEvent(session$clientData$url_search, {
    query <- parseQueryString(session$clientData$url_search)
    page <- query$page %||% ""
    if (!nzchar(page)) return()
    tab_map <- c(
      "/research" = "Research",
      "/lists" = "Portfolio & Watchlist",
      "/lists/portfolio" = "Portfolio & Watchlist",
      "/lists/watchlist" = "Portfolio & Watchlist",
      "/calendar" = "Earnings Calendar",
      "/insiders" = "Insiders",
      "/catalyst" = "Catalyst"
    )
    if (startsWith(page, "/ticker/")) {
      sym <- sub("/ticker/", "", page)
      if (nzchar(sym)) {
        selected_ticker(toupper(sym))
        updateNavbarPage(session, "main_nav", selected = "Research")
      }
    } else {
      tab <- tab_map[[page]]
      if (!is.null(tab)) {
        updateNavbarPage(session, "main_nav", selected = tab)
      }
    }
  }, once = TRUE)

  observeEvent(input$nav_pop, {
    req(input$nav_pop)
    page <- input$nav_pop
    if (!nzchar(page)) {
      selected_ticker(NULL)
      return()
    }
    tab_map <- c(
      "/research" = "Research",
      "/lists" = "Portfolio & Watchlist",
      "/lists/portfolio" = "Portfolio & Watchlist",
      "/lists/watchlist" = "Portfolio & Watchlist",
      "/calendar" = "Earnings Calendar",
      "/insiders" = "Insiders",
      "/catalyst" = "Catalyst"
    )
    if (startsWith(page, "/ticker/")) {
      sym <- sub("/ticker/", "", page)
      if (nzchar(sym)) {
        selected_ticker(toupper(sym))
        updateNavbarPage(session, "main_nav", selected = "Research")
      }
    } else {
      tab <- tab_map[[page]]
      if (!is.null(tab)) {
        selected_ticker(NULL)
        updateNavbarPage(session, "main_nav", selected = tab)
      }
    }
  })

  observeEvent(input$ticker_pill_clicked, {
    symbol <- normalize_tickers(input$ticker_pill_clicked)
    if (length(symbol)) {
      selected_ticker(symbol[[1]])
      updateNavbarPage(session, "main_nav", selected = "Research")
      session$updateQueryString(paste0("?page=/ticker/", symbol[[1]]), mode = "push")
    }
  })

  observeEvent(input$research_go, {
    symbol <- normalize_tickers(input$research_ticker)
    if (length(symbol)) {
      selected_ticker(symbol[[1]])
      updateNavbarPage(session, "main_nav", selected = "Research")
      session$updateQueryString(paste0("?page=/ticker/", symbol[[1]]), mode = "push")
      result <- withProgress(message = paste0("Loading research for ", symbol[[1]]), value = 0, {
        progress_fn <- function(val, msg) setProgress(value = val, detail = msg)
        ensure_research_symbol(symbol[[1]], progress_fn = progress_fn)
      })
      showNotification(paste(result$title, result$message), type = "message", duration = 4)
      touch_app()
    }
  })

  observeEvent(input$research_new_search, {
    selected_ticker(NULL)
    session$updateQueryString("?page=/research", mode = "push")
  })

  observeEvent(input$close_ticker_detail, {
    selected_ticker(NULL)
    session$updateQueryString("?page=/research", mode = "push")
  })

  observeEvent(input$main_nav, {
    if (input$main_nav != "Research") {
      selected_ticker(NULL)
    }
  })

  observeEvent(input$detail_view_insiders, {
    req(selected_ticker())
    updateNavbarPage(session, "main_nav", selected = "Insiders")
    updateTextInput(session, "single_insider_symbol", value = selected_ticker())
  })

  observeEvent(input$detail_refresh_forecast, {
    req(selected_ticker())
    on.exit(session$sendCustomMessage("restoreButton", list(id = "detail_refresh_forecast", label = "Refresh analyst forecast")))
    result <- withProgress(message = "Refreshing analyst forecast", value = 0, {
      setProgress(0.4, detail = selected_ticker())
      out <- refresh_forecast_symbols(selected_ticker())
      setProgress(1, detail = "Forecast refreshed")
      out
    })
    showNotification(paste(result$title, result$message), type = "success", duration = 5)
    touch_app()
  })

  observeEvent(input$detail_refresh_ticker, {
    req(selected_ticker())
    on.exit(session$sendCustomMessage("restoreButton", list(id = "detail_refresh_ticker", label = "Refresh ticker data")))
    result <- withProgress(message = paste0("Refreshing ", selected_ticker()), value = 0, {
      progress_fn <- function(val, msg) setProgress(value = val, detail = msg)
      ensure_research_symbol(selected_ticker(), progress_fn = progress_fn, force = TRUE)
    })
    showNotification(paste(result$title, result$message), type = "success", duration = 5)
    touch_app()
  })

  output$research_ticker_input <- renderUI({
    if (is.null(selected_ticker()) || !nzchar(selected_ticker())) {
      div(
        class = "two-column",
        section_card(
          "Research a ticker",
          NULL,
          div(
            class = "toolbar-inline",
            textInput("research_ticker", "Ticker", placeholder = "MU", width = "180px"),
            actionButton("research_go", "Research", class = "btn-primary")
          ),
          p("Type a ticker symbol to view earnings, insider activity, analyst forecasts, and price charts.", style = "color: var(--muted); margin-top: 12px;")
        )
      )
    }
  })

  output$research_ticker_detail <- renderUI({
    req(selected_ticker())
    app_refresh()
    page_ticker_detail_ui(selected_ticker())
  })

  page_home_server(input, output, session, app_refresh)
  page_portfolio_server(input, output, session, app_refresh, touch_app)
  page_watchlist_server(input, output, session, app_refresh, touch_app)
  page_calendar_server(input, output, session, app_refresh, touch_app)
  page_insiders_server(input, output, session, app_refresh, touch_app)
  page_catalyst_server(input, output, session, app_refresh, touch_app)
  page_settings_server(input, output, session, touch_app)
}

shinyApp(app_ui, server)

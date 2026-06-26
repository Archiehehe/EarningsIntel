hero_section <- function(label, title, subtitle, controls = NULL) {
  div(
    class = "hero-section",
    div(
      div(class = "eyebrow", label),
      h1(title),
      p(subtitle)
    ),
    div(class = "hero-controls", controls)
  )
}

section_card <- function(title, subtitle = NULL, ..., class = "") {
  div(
    class = paste("section-card", class),
    div(
      class = "section-card-header",
      div(h3(title), if (!is.null(subtitle)) p(subtitle))
    ),
    ...
  )
}

metric_card <- function(label, value, tone = "blue") {
  div(
    class = paste("metric-card", paste0("tone-", tone)),
    div(class = "metric-label", label),
    div(class = "metric-value", fmt_missing(value))
  )
}

metric_grid <- function(...) {
  div(class = "metric-grid", ...)
}

gateway_card <- function(title, body, button_label, input_id, tone = "cyan") {
  div(
    class = paste("gateway-card", paste0("tone-", tone)),
    div(
      class = "gateway-card-copy",
      h3(title),
      p(body)
    ),
    actionButton(input_id, button_label, class = "gateway-button")
  )
}

scope_toggle <- function(input_id, selected = "portfolio", include_all = TRUE) {
  choices <- c("Portfolio" = "portfolio", "Watchlist" = "watchlist")
  if (include_all) choices <- c(choices, "All" = "all")
  div(
    class = "segmented-control",
    shiny::radioButtons(input_id, NULL, choices = choices, selected = selected, inline = TRUE)
  )
}

ui_ticker_pill <- function(symbol) {
  symbol <- normalize_tickers(symbol)
  if (!length(symbol)) {
    return(htmltools::span(class = "muted-cell", dash()))
  }
  htmltools::tags$button(
    type = "button",
    class = "ticker-pill",
    `data-symbol` = symbol[[1]],
    symbol[[1]]
  )
}

delete_button <- function(symbol, scope) {
  cls <- if (scope == "portfolio") "delete-portfolio" else "delete-watchlist"
  htmltools::tags$button(
    type = "button",
    class = paste("row-action", cls),
    `data-symbol` = symbol,
    `data-loading` = NA,
    "Delete"
  )
}

empty_state <- function(title, detail) {
  div(class = "empty-state", h4(title), p(detail))
}

dt_options <- function(page_length = 10) {
  list(
    dom = "tip",
    pageLength = page_length,
    autoWidth = FALSE,
    scrollX = TRUE,
    language = list(emptyTable = "No rows available")
  )
}

render_dt <- function(data, page_length = 10) {
  DT::datatable(
    data,
    escape = FALSE,
    rownames = FALSE,
    options = dt_options(page_length),
    class = "compact stripe hover"
  )
}

refresh_notice <- function(result) {
  div(
    class = paste("run-notice", if (identical(result$status, "ok")) "run-ok" else "run-warn"),
    strong(result$title),
    span(result$message)
  )
}

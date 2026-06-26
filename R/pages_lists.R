page_lists_content <- function() {
  tabsetPanel(
    id = "lists_tabs",
    tabPanel("Portfolio", page_portfolio_content()),
    tabPanel("Watchlist", page_watchlist_content())
  )
}

page_lists_nav <- function() {
  bslib::nav_panel("Portfolio & Watchlist", page_lists_content())
}

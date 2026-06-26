catalyst_ticker_pill <- function(symbol) {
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

catalyst_metrics <- function(scope) {
  symbols <- symbols_for_scope(scope)
  news <- read_store("news_items") |> dplyr::filter(.data$symbol %in% symbols)
  list(
    tracked_symbols = length(symbols),
    news_items = nrow(news),
    unique_news_symbols = length(unique(news$symbol))
  )
}

news_feed_table <- function(scope, max_items = 30) {
  symbols <- symbols_for_scope(scope)
  rows <- read_store("news_items") |>
    dplyr::filter(.data$symbol %in% symbols) |>
    dplyr::arrange(dplyr::desc(.data$fetched_at)) |>
    dplyr::slice_head(n = max_items)

  if (!nrow(rows)) {
    return(tibble::tibble(Date = character(), Ticker = character(), Headline = character(), Source = character()))
  }

  rows |>
    dplyr::transmute(
      Date = vapply(.data$published_at, fmt_date, character(1)),
      Ticker = vapply(.data$symbol, function(x) html_chr(catalyst_ticker_pill(x)), character(1)),
      Headline = vapply(seq_len(dplyr::n()), function(i) {
        h <- .data$headline[[i]]
        u <- normalize_external_url(.data$url[[i]])
        if (nzchar(u)) {
          html_chr(htmltools::tags$a(href = u, target = "_blank", class = "news-link", h))
        } else {
          h
        }
      }, character(1)),
      Source = vapply(seq_len(dplyr::n()), function(i) {
        s <- .data$source_name[[i]]
        u <- normalize_external_url(.data$url[[i]])
        if (nzchar(s) && nzchar(u)) {
          html_chr(htmltools::tags$a(href = u, target = "_blank", class = "news-link", s))
        } else if (nzchar(s)) {
          s
        } else {
          dash()
        }
      }, character(1))
    )
}

news_detail_table <- function(symbol, max_items = 50) {
  symbol <- normalize_tickers(symbol)
  if (!length(symbol)) {
    return(tibble::tibble())
  }
  symbol <- symbol[[1]]

  rows <- read_store("news_items") |>
    dplyr::filter(.data$symbol == !!symbol) |>
    dplyr::arrange(dplyr::desc(.data$fetched_at))

  if (!nrow(rows)) {
    return(tibble::tibble(Date = character(), Headline = character(), Summary = character(), Source = character()))
  }

  rows |>
    dplyr::slice_head(n = max_items) |>
    dplyr::transmute(
      Date = vapply(.data$published_at, fmt_date, character(1)),
      Headline = vapply(seq_len(dplyr::n()), function(i) {
        h <- .data$headline[[i]]
        u <- normalize_external_url(.data$url[[i]])
        if (nzchar(u)) {
          html_chr(htmltools::tags$a(href = u, target = "_blank", class = "news-link", h))
        } else {
          h
        }
      }, character(1)),
      Summary = ifelse(nzchar(.data$summary), .data$summary, dash()),
      Source = vapply(seq_len(dplyr::n()), function(i) {
        s <- .data$source_name[[i]]
        u <- normalize_external_url(.data$url[[i]])
        if (nzchar(s) && nzchar(u)) {
          html_chr(htmltools::tags$a(href = u, target = "_blank", class = "news-link", s))
        } else if (nzchar(s)) {
          s
        } else {
          dash()
        }
      }, character(1))
    )
}

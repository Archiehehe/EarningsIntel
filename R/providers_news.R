fetch_news_for_symbol <- function(symbol) {
  symbol <- normalize_tickers(symbol)
  if (!length(symbol)) {
    return(empty_news_rows())
  }
  symbol <- symbol[[1]]
  responses <- fetch_urls_parallel(news_urls_for_symbol(symbol), user_agent = sec_user_agent(), timeout = 8, max_active = 8)
  parse_news_responses_for_symbol(symbol, responses)
}

news_urls_for_symbol <- function(symbol) {
  # We fetch up to 7 sources in parallel
  # 1. SEC Atom Feed
  resolved <- resolve_company(symbol)
  cik <- resolved$cik %||% ""
  sec_url <- NULL
  if (nzchar(cik)) {
    cik_int <- as.integer(gsub("[^0-9]", "", cik))
    # Fetch all filings (type=empty) with owner=include to capture Form 4s too
    sec_url <- paste0("https://www.sec.gov/cgi-bin/browse-edgar?action=getcompany&CIK=", cik_int, "&type=&dateb=&owner=include&count=30&output=atom")
  }

  # 2-5. Google News RSS queries for PR Newswire, Business Wire, Nasdaq, and Fallback
  pr_newswire_url <- paste0("https://news.google.com/rss/search?q=", utils::URLencode(paste0(symbol, " site:prnewswire.com"), reserved = TRUE), "&hl=en-US&gl=US&ceid=US:en")
  business_wire_url <- paste0("https://news.google.com/rss/search?q=", utils::URLencode(paste0(symbol, " site:businesswire.com"), reserved = TRUE), "&hl=en-US&gl=US&ceid=US:en")
  nasdaq_url <- paste0("https://news.google.com/rss/search?q=", utils::URLencode(paste0(symbol, " site:nasdaq.com"), reserved = TRUE), "&hl=en-US&gl=US&ceid=US:en")
  google_news_url <- paste0("https://news.google.com/rss/search?q=", utils::URLencode(paste0(symbol, " stock"), reserved = TRUE), "&hl=en-US&gl=US&ceid=US:en")

  # 6. Alpha Vantage NEWS_SENTIMENT
  alpha_vantage_url <- NULL
  av_key <- optional_key("ALPHA_VANTAGE_API_KEY")
  if (nzchar(av_key)) {
    alpha_vantage_url <- paste0("https://www.alphavantage.co/query?function=NEWS_SENTIMENT&tickers=", utils::URLencode(symbol, reserved = TRUE), "&apikey=", utils::URLencode(av_key, reserved = TRUE))
  }

  # 7. Finnhub company-news
  finnhub_url <- NULL
  fh_key <- optional_key("FINNHUB_API_KEY")
  if (nzchar(fh_key)) {
    from_date <- format(Sys.Date() - 30, "%Y-%m-%d")
    to_date <- format(Sys.Date(), "%Y-%m-%d")
    finnhub_url <- paste0("https://finnhub.io/api/v1/company-news?symbol=", utils::URLencode(symbol, reserved = TRUE), "&from=", from_date, "&to=", to_date, "&token=", utils::URLencode(fh_key, reserved = TRUE))
  }

  # Combine URLs
  urls <- list()
  if (!is.null(sec_url)) urls[["sec"]] <- sec_url
  urls[["pr_newswire"]] <- pr_newswire_url
  urls[["business_wire"]] <- business_wire_url
  urls[["nasdaq"]] <- nasdaq_url
  urls[["google_news"]] <- google_news_url
  if (!is.null(alpha_vantage_url)) urls[["alpha_vantage"]] <- alpha_vantage_url
  if (!is.null(finnhub_url)) urls[["finnhub"]] <- finnhub_url

  urls
}

parse_news_responses_for_symbol <- function(symbol, responses) {
  # Parse each source
  rows_list <- list()

  # SEC Edgar
  if (!is.null(responses$sec) && is_successful_response(responses$sec)) {
    rows_list[[length(rows_list) + 1]] <- parse_atom_feed(symbol, httr2::resp_body_string(responses$sec), "SEC EDGAR")
  }

  # PR Newswire
  if (!is.null(responses$pr_newswire) && is_successful_response(responses$pr_newswire)) {
    rows_list[[length(rows_list) + 1]] <- parse_rss_items(symbol, httr2::resp_body_string(responses$pr_newswire), "PR Newswire")
  }

  # Business Wire
  if (!is.null(responses$business_wire) && is_successful_response(responses$business_wire)) {
    rows_list[[length(rows_list) + 1]] <- parse_rss_items(symbol, httr2::resp_body_string(responses$business_wire), "Business Wire")
  }

  # Nasdaq
  if (!is.null(responses$nasdaq) && is_successful_response(responses$nasdaq)) {
    rows_list[[length(rows_list) + 1]] <- parse_rss_items(symbol, httr2::resp_body_string(responses$nasdaq), "Nasdaq RSS")
  }

  # Google News (fallback)
  if (!is.null(responses$google_news) && is_successful_response(responses$google_news)) {
    rows_list[[length(rows_list) + 1]] <- parse_rss_items(symbol, httr2::resp_body_string(responses$google_news), "Google News")
  }

  # Alpha Vantage
  if (!is.null(responses$alpha_vantage) && is_successful_response(responses$alpha_vantage)) {
    rows_list[[length(rows_list) + 1]] <- parse_alpha_vantage_news(symbol, httr2::resp_body_string(responses$alpha_vantage))
  }

  # Finnhub
  if (!is.null(responses$finnhub) && is_successful_response(responses$finnhub)) {
    rows_list[[length(rows_list) + 1]] <- parse_finnhub_news(symbol, httr2::resp_body_string(responses$finnhub))
  }

  combined <- dplyr::bind_rows(rows_list)
  if (!nrow(combined)) {
    return(empty_news_rows())
  }

  combined |>
    dplyr::filter(nzchar(.data$headline)) |>
    dplyr::distinct(.data$headline, .keep_all = TRUE) |>
    dplyr::distinct(.data$url, .keep_all = TRUE)
}

fetch_news_for_symbols_batch <- function(symbols) {
  symbols <- normalize_tickers(symbols)
  if (!length(symbols)) return(empty_news_rows())
  urls <- list()
  lookup <- tibble::tibble(key = character(), symbol = character(), source = character())
  for (symbol in symbols) {
    symbol_urls <- news_urls_for_symbol(symbol)
    for (source in names(symbol_urls)) {
      key <- paste(symbol, source, sep = "::")
      urls[[key]] <- symbol_urls[[source]]
      lookup <- dplyr::bind_rows(lookup, tibble::tibble(key = key, symbol = symbol, source = source))
    }
  }
  responses <- fetch_urls_parallel(urls, user_agent = sec_user_agent(), timeout = 8, max_active = 30)
  rows <- purrr::map_dfr(seq_len(nrow(lookup)), function(i) {
    key <- lookup$key[[i]]
    response <- responses[[key]] %||% NULL
    if (!is_successful_response(response)) return(empty_news_rows())
    parse_single_news_response(lookup$symbol[[i]], lookup$source[[i]], httr2::resp_body_string(response))
  })
  if (!nrow(rows)) return(empty_news_rows())
  rows |>
    dplyr::filter(nzchar(.data$headline)) |>
    dplyr::mutate(url = vapply(.data$url, normalize_external_url, character(1))) |>
    dplyr::distinct(.data$headline, .keep_all = TRUE) |>
    dplyr::distinct(.data$url, .keep_all = TRUE) |>
    dplyr::group_by(.data$symbol) |>
    dplyr::slice_head(n = 60) |>
    dplyr::ungroup()
}

parse_single_news_response <- function(symbol, source, body) {
  switch(source,
    sec = parse_atom_feed(symbol, body, "SEC EDGAR"),
    pr_newswire = parse_rss_items(symbol, body, "PR Newswire"),
    business_wire = parse_rss_items(symbol, body, "Business Wire"),
    nasdaq = parse_rss_items(symbol, body, "Nasdaq RSS"),
    google_news = parse_rss_items(symbol, body, "Google News"),
    alpha_vantage = parse_alpha_vantage_news(symbol, body),
    finnhub = parse_finnhub_news(symbol, body),
    empty_news_rows()
  )
}

parse_atom_feed <- function(symbol, xml_text, source_name) {
  doc <- tryCatch(rvest::read_html(xml_text), error = function(e) NULL)
  if (is.null(doc)) return(empty_news_rows())
  entries <- rvest::html_elements(doc, "entry")
  if (!length(entries)) return(empty_news_rows())
  purrr::map_dfr(seq_len(min(length(entries), 10)), function(i) {
    entry <- entries[[i]]
    headline <- tryCatch(rvest::html_element(entry, "title") |> rvest::html_text2(), error = function(e) "")
    link <- normalize_external_url(tryCatch(rvest::html_element(entry, "link") |> rvest::html_attr("href"), error = function(e) ""))
    pub_date <- tryCatch(rvest::html_element(entry, "updated") |> rvest::html_text2(), error = function(e) "")
    summary <- tryCatch(rvest::html_element(entry, "summary") |> rvest::html_text2(), error = function(e) "")
    if (!nzchar(headline)) return(empty_news_rows())
    parsed_date <- parse_provider_date(pub_date)
    published <- if (is.na(parsed_date)) pub_date else as.character(parsed_date)
    summary <- substr(clean_html_text(summary %||% ""), 1, 300)
    tibble::tibble(
      symbol = symbol, headline = headline, url = ifelse(nzchar(link), link, ""),
      source_name = source_name, published_at = published, summary = summary,
      fetched_at = format(Sys.time(), "%Y-%m-%d %H:%M:%S")
    )
  }) |> dplyr::filter(nzchar(.data$headline))
}

parse_rss_items <- function(symbol, xml_text, source_name) {
  doc <- tryCatch(rvest::read_html(xml_text), error = function(e) NULL)
  if (is.null(doc)) return(empty_news_rows())
  items <- rvest::html_elements(doc, "item")
  if (!length(items)) return(empty_news_rows())
  purrr::map_dfr(seq_len(min(length(items), 15)), function(i) {
    item <- items[[i]]
    headline <- tryCatch(rvest::html_element(item, "title") |> rvest::html_text2(), error = function(e) "")
    link <- normalize_external_url(tryCatch(rvest::html_element(item, "link") |> rvest::html_text2(), error = function(e) ""))
    pub_date <- tryCatch(rvest::html_element(item, "pubDate") |> rvest::html_text2(), error = function(e) "")
    item_source <- tryCatch(rvest::html_element(item, "source") |> rvest::html_text2(), error = function(e) "")
    if (!nzchar(headline)) return(empty_news_rows())
    parsed_date <- parse_provider_date(pub_date)
    published <- if (is.na(parsed_date)) pub_date else as.character(parsed_date)
    summary <- tryCatch(rvest::html_element(item, "description") |> rvest::html_text2(), error = function(e) "")
    summary <- substr(clean_html_text(summary), 1, 300)
    tibble::tibble(
      symbol = symbol, headline = headline, url = link,
      source_name = ifelse(nzchar(item_source), item_source, source_name),
      published_at = published, summary = summary,
      fetched_at = format(Sys.time(), "%Y-%m-%d %H:%M:%S")
    )
  }) |> dplyr::filter(nzchar(.data$headline))
}

parse_alpha_vantage_news <- function(symbol, body) {
  payload <- tryCatch(jsonlite::fromJSON(body, simplifyVector = FALSE), error = function(e) list())
  feed <- payload$feed %||% list()
  if (!length(feed)) return(empty_news_rows())

  purrr::map_dfr(head(feed, 20), function(item) {
    headline <- item$title %||% ""
    url <- normalize_external_url(item$url %||% "")
    pub_time <- item$time_published %||% ""
    summary <- item$summary %||% ""
    source <- item$source %||% "Alpha Vantage"

    if (!nzchar(headline)) return(empty_news_rows())

    # Parse sentiment if available
    sentiment_label <- ""
    sentiment_score <- ""
    tickers <- item$ticker_sentiment %||% list()
    for (t in tickers) {
      if (toupper(t$ticker %||% "") == symbol) {
        sentiment_label <- t$ticker_sentiment_label %||% ""
        sentiment_score <- t$ticker_sentiment_score %||% ""
        break
      }
    }

    # Append sentiment to summary/headline for premium display
    if (nzchar(sentiment_label)) {
      summary <- paste0("[Sentiment: ", sentiment_label, " (", sentiment_score, ")] ", summary)
    }

    # Format date: 20230615T163000 -> 2023-06-15 16:30:00
    published <- pub_time
    if (grepl("^\\d{8}T\\d{6}$", pub_time)) {
      pub_time_formatted <- gsub("(\\d{4})(\\d{2})(\\d{2})T(\\d{2})(\\d{2})(\\d{2})", "\\1-\\2-\\3 \\4:\\5:\\6", pub_time)
      parsed_date <- parse_provider_date(pub_time_formatted)
      if (!is.na(parsed_date)) {
        published <- as.character(parsed_date)
      }
    } else {
      parsed_date <- parse_provider_date(pub_time)
      if (!is.na(parsed_date)) {
        published <- as.character(parsed_date)
      }
    }

    tibble::tibble(
      symbol = symbol,
      headline = headline,
      url = url,
      source_name = source,
      published_at = published,
      summary = substr(clean_html_text(summary), 1, 300),
      fetched_at = format(Sys.time(), "%Y-%m-%d %H:%M:%S")
    )
  })
}

parse_finnhub_news <- function(symbol, body) {
  feed <- tryCatch(jsonlite::fromJSON(body, simplifyVector = FALSE), error = function(e) list())
  if (!length(feed)) return(empty_news_rows())

  purrr::map_dfr(head(feed, 20), function(item) {
    headline <- item$headline %||% ""
    url <- normalize_external_url(item$url %||% "")
    dt <- item$datetime %||% NULL
    summary <- item$summary %||% ""
    source <- item$source %||% "Finnhub News"

    if (!nzchar(headline)) return(empty_news_rows())

    published <- ""
    if (!is.null(dt)) {
      published <- as.character(as.Date(as.POSIXct(as.numeric(dt), origin = "1970-01-01")))
    }

    tibble::tibble(
      symbol = symbol,
      headline = headline,
      url = url,
      source_name = source,
      published_at = published,
      summary = substr(clean_html_text(summary), 1, 300),
      fetched_at = format(Sys.time(), "%Y-%m-%d %H:%M:%S")
    )
  })
}

empty_news_rows <- function() {
  as.data.frame(setNames(rep(list(character()), length(store_schema("news_items"))), store_schema("news_items")))
}

refresh_news_scope <- function(scope, progress_fn = NULL) {
  symbols <- symbols_for_scope(scope)
  if (!length(symbols)) {
    return(list(status = "ok", title = "No symbols.", message = "Add symbols before fetching news."))
  }
  batch_size <- suppressWarnings(as.integer(Sys.getenv("EI_NEWS_BATCH_SIZE", "12")))
  if (is.na(batch_size) || batch_size < 1L) batch_size <- 12L
  batches <- split(symbols, ceiling(seq_along(symbols) / batch_size))

  all_rows <- purrr::map_dfr(seq_along(batches), function(idx) {
    batch <- batches[[idx]]
    if (is.function(progress_fn)) {
      progress_fn(idx / length(batches) * 0.85, paste0("Fetching news batch ", idx, " of ", length(batches)))
    }
    fetch_news_for_symbols_batch(batch)
  })

  if (is.function(progress_fn)) progress_fn(0.9, "Saving news to database...")
  if (nrow(all_rows)) {
    all_rows <- all_rows |> dplyr::filter(nzchar(.data$symbol))
  }
  current <- read_store("news_items")
  write_store("news_items", dplyr::bind_rows(current, all_rows) |> dplyr::distinct(.data$url, .keep_all = TRUE))
  msg <- glue::glue("{length(symbols)} symbols checked; {nrow(all_rows)} news items cached.")
  append_provider_run("multi_source_news", "news", scope, length(symbols), nrow(all_rows), nrow(all_rows), status = "ok", message = msg)
  if (is.function(progress_fn)) progress_fn(1.0, "News refresh complete")
  list(status = "ok", title = "News refresh complete.", message = msg)
}

normalize_external_url <- function(url) {
  url <- trimws(as.character(url %||% ""))
  if (!nzchar(url)) return("")
  if (grepl("^https?://", url, ignore.case = TRUE)) return(url)
  if (grepl("^www\\.", url, ignore.case = TRUE)) return(paste0("https://", url))
  ""
}

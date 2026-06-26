empty_upcoming_rows <- function() {
  as.data.frame(setNames(rep(list(character()), length(store_schema("upcoming_earnings"))), store_schema("upcoming_earnings")))
}

empty_reported_rows <- function() {
  as.data.frame(setNames(rep(list(character()), length(store_schema("reported_earnings"))), store_schema("reported_earnings")))
}

status_priority <- function(status) {
  dplyr::case_when(
    status == "CONFIRMED" ~ 4,
    status == "ESTIMATED" ~ 3,
    status == "PROJECTED" ~ 2,
    TRUE ~ 1
  )
}

merge_earnings_events <- function(rows) {
  if (!nrow(rows)) {
    return(empty_upcoming_rows())
  }
  rows <- rows |>
    dplyr::mutate(
      event_status = toupper(.data$event_status),
      confidence_status = toupper(.data$confidence_status),
      event_date = as.character(as.Date(.data$event_date)),
      priority = status_priority(.data$event_status),
      fetched_sort = suppressWarnings(as.POSIXct(.data$fetched_at))
    ) |>
    dplyr::filter(!is.na(as.Date(.data$event_date)))

  conflict_rows <- rows |>
    dplyr::filter(.data$event_status != "PROJECTED") |>
    dplyr::group_by(.data$symbol) |>
    dplyr::filter(dplyr::n_distinct(.data$event_date) > 1) |>
    dplyr::ungroup()

  if (nrow(conflict_rows)) {
    conflicts <- conflict_rows |>
      dplyr::group_by(.data$symbol) |>
      dplyr::summarise(
        field = "event_date",
        source_a = dplyr::first(.data$source_provider),
        value_a = dplyr::first(.data$event_date),
        source_b = dplyr::last(.data$source_provider),
        value_b = dplyr::last(.data$event_date),
        detected_at = format(Sys.time(), "%Y-%m-%d %H:%M:%S"),
        severity = "medium",
        notes = "Non-projected public sources disagreed on earnings date.",
        .groups = "drop"
      )
    write_store("source_conflicts", dplyr::bind_rows(read_store("source_conflicts"), conflicts))
    rows$source_conflict[rows$symbol %in% conflicts$symbol] <- "TRUE"
  }

  rows |>
    dplyr::arrange(.data$symbol, dplyr::desc(.data$priority), dplyr::desc(!is.na(.data$eps_estimate)), dplyr::desc(.data$fetched_sort)) |>
    dplyr::group_by(.data$symbol) |>
    dplyr::slice_head(n = 1) |>
    dplyr::ungroup() |>
    dplyr::select(dplyr::all_of(store_schema("upcoming_earnings")))
}

reported_provider_priority <- function(provider) {
  dplyr::case_when(
    grepl("fmp", provider, ignore.case = TRUE) ~ 100,
    grepl("earningsapi", provider, ignore.case = TRUE) ~ 95,
    grepl("alpha", provider, ignore.case = TRUE) ~ 90,
    grepl("nasdaq_calendar_api_reported", provider, ignore.case = TRUE) ~ 85,
    grepl("twelve", provider, ignore.case = TRUE) ~ 80,
    grepl("api_ninjas", provider, ignore.case = TRUE) ~ 70,
    grepl("sec_companyfacts", provider, ignore.case = TRUE) ~ 50,
    TRUE ~ 10
  )
}

has_clean_number <- function(values) {
  vapply(values, function(value) !is.na(clean_provider_numeric(value)), logical(1))
}

merge_reported_events <- function(rows) {
  if (!nrow(rows)) {
    return(empty_reported_rows())
  }
  fill_cols <- c("eps_estimate", "eps_actual", "beat_miss", "surprise_pct")
  exact_rows <- rows |>
    dplyr::mutate(
      report_date = as.character(as.Date(.data$report_date)),
      has_actual = has_clean_number(.data$eps_actual),
      has_estimate = has_clean_number(.data$eps_estimate),
      provider_priority = reported_provider_priority(.data$source_provider),
      fetched_sort = suppressWarnings(as.POSIXct(.data$fetched_at)),
      score = .data$has_actual * 10 + .data$has_estimate * 10 + .data$provider_priority / 100
    ) |>
    dplyr::filter(!is.na(as.Date(.data$report_date))) |>
    dplyr::arrange(.data$symbol, .data$report_date, dplyr::desc(.data$score), dplyr::desc(.data$fetched_sort)) |>
    dplyr::group_by(.data$symbol, .data$report_date) |>
    fill_reported_cols(fill_cols) |>
    dplyr::slice_head(n = 1) |>
    dplyr::ungroup() |>
    recompute_reported_surprise()

  exact_rows |>
    dplyr::arrange(.data$symbol, dplyr::desc(as.Date(.data$report_date)), dplyr::desc(.data$score), dplyr::desc(.data$fetched_sort)) |>
    dplyr::group_by(.data$symbol) |>
    dplyr::mutate(
      report_date_parsed = as.Date(.data$report_date),
      days_from_prev = as.numeric(dplyr::lag(.data$report_date_parsed) - .data$report_date_parsed),
      event_group = cumsum(dplyr::coalesce(.data$days_from_prev > 10, TRUE))
    ) |>
    dplyr::group_by(.data$symbol, .data$event_group) |>
    dplyr::arrange(dplyr::desc(.data$score), dplyr::desc(.data$fetched_sort), dplyr::desc(.data$report_date_parsed), .by_group = TRUE) |>
    fill_reported_cols(fill_cols) |>
    dplyr::slice_head(n = 1) |>
    dplyr::ungroup() |>
    recompute_reported_surprise() |>
    dplyr::arrange(.data$symbol, dplyr::desc(as.Date(.data$report_date))) |>
    dplyr::group_by(.data$symbol) |>
    dplyr::slice_head(n = as.integer(read_settings()$ticker_history_quarters %||% 12L)) |>
    dplyr::ungroup() |>
    dplyr::select(dplyr::all_of(store_schema("reported_earnings")))
}

fill_reported_cols <- function(rows, fill_cols) {
  rows |>
    dplyr::mutate(dplyr::across(dplyr::all_of(fill_cols), ~ {
      candidates <- .x[!is.na(.x) & nzchar(.x) & tolower(.x) != "na"]
      if (length(candidates)) candidates[[1]] else .x[[1]]
    }))
}

recompute_reported_surprise <- function(rows) {
  rows |>
    dplyr::mutate(
      estimate_num = vapply(.data$eps_estimate, clean_provider_numeric, numeric(1)),
      actual_num = vapply(.data$eps_actual, clean_provider_numeric, numeric(1)),
      surprise_num = .data$actual_num - .data$estimate_num,
      beat_miss = ifelse(
        !nzchar(.data$beat_miss %||% "") & !is.na(.data$estimate_num) & !is.na(.data$actual_num),
        dplyr::case_when(
          .data$surprise_num > 0 ~ "Beat",
          .data$surprise_num < 0 ~ "Miss",
          TRUE ~ "Meet"
        ),
        .data$beat_miss
      ),
      surprise_pct = ifelse(
        !nzchar(.data$surprise_pct %||% "") & !is.na(.data$estimate_num) & !is.na(.data$actual_num) & abs(.data$estimate_num) > 0,
        as.character(round(.data$surprise_num / abs(.data$estimate_num) * 100, 2)),
        .data$surprise_pct
      )
    ) |>
    dplyr::mutate(
      beat_miss = unname(.data$beat_miss),
      surprise_pct = unname(.data$surprise_pct)
    ) |>
    dplyr::select(-"estimate_num", -"actual_num", -"surprise_num")
}

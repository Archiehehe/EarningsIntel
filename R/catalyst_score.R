catalyst_score_row <- function(days_left, event_status, confidence_status, historical_reaction = NA_real_, insider_attention = 0, completeness = 0, conflict = FALSE) {
  urgency <- if (is.na(days_left)) 0 else max(0, min(35, 35 - days_left * 0.8))
  confidence <- dplyr::case_when(
    event_status == "CONFIRMED" ~ 20,
    event_status == "ESTIMATED" ~ 14,
    event_status == "PROJECTED" ~ 7,
    TRUE ~ 2
  )
  confidence <- confidence + dplyr::case_when(
    confidence_status == "HIGH" ~ 5,
    confidence_status == "MEDIUM" ~ 2,
    confidence_status == "LOW" ~ 0,
    TRUE ~ 0
  )
  reaction <- if (is.na(historical_reaction)) 0 else min(20, abs(historical_reaction) * 2)
  insider_attention <- ifelse(is.na(insider_attention), 0, insider_attention)
  historical_reaction <- ifelse(is.na(historical_reaction), NA_real_, historical_reaction)
  completeness <- ifelse(is.na(completeness), 0, completeness)
  insider <- min(10, abs(insider_attention))
  complete <- min(10, completeness)
  penalty <- 0
  if (event_status == "PROJECTED") penalty <- penalty + 8
  if (isTRUE(conflict)) penalty <- penalty + 12
  max(0, min(100, round(urgency + confidence + reaction + insider + complete - penalty)))
}

catalyst_primary_reason <- function(days_left, status, reaction, insider_sells, projected, conflict) {
  if (isTRUE(conflict)) return("Conflicting source data; verify before acting.")
  if (isTRUE(projected)) return("Projected date only; verify before acting.")
  if (!is.na(days_left) && days_left <= 14 && !is.na(reaction) && abs(reaction) >= 5) return(glue::glue("Earnings in {days_left} days; high historical reaction."))
  if (insider_sells > 0) return("Recent insider open-market sale near earnings window.")
  if (!is.na(days_left)) return(glue::glue("Earnings in {days_left} days."))
  "Missing event data; refresh sources."
}

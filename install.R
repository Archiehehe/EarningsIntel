packages <- c(
  "shiny",
  "bslib",
  "DT",
  "httr2",
  "rvest",
  "dplyr",
  "tidyr",
  "purrr",
  "stringr",
  "lubridate",
  "readr",
  "jsonlite",
  "htmltools",
  "shinycssloaders",
  "scales",
  "glue",
  "testthat"
)

missing <- packages[!vapply(packages, requireNamespace, logical(1), quietly = TRUE)]
if (length(missing)) {
  install.packages(missing, repos = "https://cloud.r-project.org")
}

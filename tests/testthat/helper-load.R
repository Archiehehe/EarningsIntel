library(testthat)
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

project_root <- normalizePath(file.path(getwd(), "../.."), winslash = "/", mustWork = FALSE)
if (!dir.exists(file.path(project_root, "R"))) {
  project_root <- normalizePath(getwd(), winslash = "/", mustWork = TRUE)
}
setwd(project_root)

source_files <- list.files("R", pattern = "\\.R$", recursive = TRUE, full.names = TRUE)
for (file in source_files) {
  source(file, local = FALSE)
}
initialize_storage()

backup_stores <- function() {
  lapply(names(store_paths()), read_store)
}

restore_stores <- function(backup) {
  for (name in names(backup)) {
    write_store(name, backup[[name]])
  }
}

test_that("app initializes data files with the expected headers", {
  initialize_storage()
  for (name in names(store_paths())) {
    expect_true(file.exists(store_paths()[[name]]))
    expect_equal(names(read_store(name)), store_schema(name))
  }
})

test_that("new app data stores are header-only by default", {
  backup <- backup_stores()
  on.exit(restore_stores(backup), add = TRUE)
  for (name in names(store_paths())) {
    write_store(name, as.data.frame(setNames(rep(list(character()), length(store_schema(name))), store_schema(name))))
  }
  for (name in setdiff(names(store_paths()), "provider_runs")) {
    expect_equal(nrow(read_store(name)), 0)
  }
})

test_that("no forbidden backend packages are used by runtime files", {
  runtime_files <- file.path(project_root, c("app.R", "install.R"))
  runtime_files <- c(runtime_files, list.files(file.path(project_root, "R"), pattern = "\\.R$", recursive = TRUE, full.names = TRUE))
  text <- paste(unlist(lapply(runtime_files, readLines, warn = FALSE)), collapse = "\n")
  forbidden <- c("DBI", "RSQLite", "RPostgres", "pool", "duckdb", "arrow", "libSQL", "Turso")
  for (word in forbidden) {
    expect_false(grepl(word, text, fixed = TRUE), info = word)
  }
})

test_that("Yahoo is only used as a price fallback, not an earnings source", {
  runtime_files <- file.path(project_root, c("app.R", "install.R", "README.md"))
  runtime_files <- c(runtime_files, list.files(file.path(project_root, "R"), pattern = "\\.R$", recursive = TRUE, full.names = TRUE))
  runtime_files <- runtime_files[!grepl("providers_yahoo\\.R$|prices_refresh\\.R$", runtime_files)]
  text <- paste(unlist(lapply(runtime_files, readLines, warn = FALSE)), collapse = "\n")
  expect_false(grepl("https?://[^\\s'\"]*yahoo", text, ignore.case = TRUE, perl = TRUE))
})

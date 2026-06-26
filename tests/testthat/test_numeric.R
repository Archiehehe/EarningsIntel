test_that("numeric sanitizer parses provider values and preserves zero", {
  expect_equal(clean_provider_numeric("2.59"), 2.59)
  expect_equal(clean_provider_numeric("-1.31"), -1.31)
  expect_equal(clean_provider_numeric("$499.40"), 499.40)
  expect_equal(clean_provider_numeric("($0.06)"), -0.06)
  expect_equal(clean_provider_numeric("1,607"), 1607)
  expect_equal(clean_provider_numeric("0"), 0)
  expect_equal(clean_provider_numeric("0.00"), 0)
})

test_that("numeric sanitizer rejects missing and provider error strings", {
  expect_true(is.na(clean_provider_numeric("")))
  expect_true(is.na(clean_provider_numeric("-")))
  expect_true(is.na(clean_provider_numeric("N/A")))
  expect_true(is.na(clean_provider_numeric("premium subscribers only")))
  expect_true(is.na(clean_provider_numeric("api-ninjas.com/pricing")))
  expect_true(is.na(clean_provider_numeric("{\"error\":\"forbidden\"}")))
})

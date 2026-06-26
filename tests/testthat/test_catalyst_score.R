test_that("catalyst score ranks nearer events higher", {
  near <- catalyst_score_row(3, "CONFIRMED", "HIGH", 5, 1, 10, FALSE)
  far <- catalyst_score_row(60, "CONFIRMED", "HIGH", 5, 1, 10, FALSE)
  expect_gt(near, far)
})

test_that("catalyst score penalizes projected, conflicting, and missing data", {
  strong <- catalyst_score_row(5, "CONFIRMED", "HIGH", 5, 2, 10, FALSE)
  weak <- catalyst_score_row(5, "PROJECTED", "LOW", NA_real_, 0, 0, TRUE)
  expect_gt(strong, weak)
})

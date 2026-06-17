package main

import (
	"fmt"
	"regexp"
)

var sensitiveLogPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)(api key(?: as)?\s+)[A-Za-z0-9_-]+`),
	regexp.MustCompile(`(?i)(apikey=)[^&\s]+`),
	regexp.MustCompile(`(?i)(token=)[^&\s]+`),
}

func sanitizeLogError(err error) string {
	if err == nil {
		return "<nil>"
	}

	value := fmt.Sprint(err)
	for _, pattern := range sensitiveLogPatterns {
		value = pattern.ReplaceAllString(value, `${1}[redacted]`)
	}

	return value
}

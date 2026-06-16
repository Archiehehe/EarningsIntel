package tickers

import (
	"regexp"
	"strings"
)

var splitter = regexp.MustCompile(`[\s,;]+`)

func ParseMany(input string) []string {
	parts := splitter.Split(input, -1)

	seen := map[string]bool{}
	var tickers []string

	for _, part := range parts {
		ticker := strings.ToUpper(strings.TrimSpace(part))
		ticker = strings.Trim(ticker, ".")

		if ticker == "" {
			continue
		}

		if seen[ticker] {
			continue
		}

		seen[ticker] = true
		tickers = append(tickers, ticker)
	}

	return tickers
}

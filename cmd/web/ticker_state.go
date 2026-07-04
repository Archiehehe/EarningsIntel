package main

import (
	"net/http"
	"strings"

	"insider-earnings-tracker/internal/config"
)

const lastTickerCookieName = "earnings_intel_last_ticker"

func normalizeRememberedTicker(value string) string {
	value = strings.ToUpper(strings.TrimSpace(value))
	if value == "" {
		return ""
	}

	var builder strings.Builder
	for _, r := range value {
		switch {
		case r >= 'A' && r <= 'Z':
			builder.WriteRune(r)
		case r >= '0' && r <= '9':
			builder.WriteRune(r)
		case r == '.' || r == '-':
			builder.WriteRune(r)
		}
	}

	cleaned := builder.String()
	if len(cleaned) > 12 {
		cleaned = cleaned[:12]
	}

	return cleaned
}

func rememberTicker(w http.ResponseWriter, ticker string) {
	ticker = normalizeRememberedTicker(ticker)
	if ticker == "" {
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     lastTickerCookieName,
		Value:    ticker,
		Path:     "/",
		MaxAge:   60 * 60 * 24 * 30,
		SameSite: http.SameSiteLaxMode,
	})
}

func readRememberedTicker(r *http.Request) string {
	cookie, err := r.Cookie(lastTickerCookieName)
	if err != nil {
		return ""
	}

	return normalizeRememberedTicker(cookie.Value)
}

func preferredTicker(r *http.Request, explicit string) string {
	if ticker := normalizeRememberedTicker(explicit); ticker != "" {
		return ticker
	}

	return readRememberedTicker(r)
}

func hasHistoryProviderConfigured(cfg config.Config) bool {
	return strings.TrimSpace(cfg.EarningsAPIKey) != "" ||
		strings.TrimSpace(cfg.FMPAPIKey) != "" ||
		strings.TrimSpace(cfg.AlphaVantageAPIKey) != "" ||
		strings.TrimSpace(cfg.TwelveDataAPIKey) != "" ||
		strings.TrimSpace(cfg.APINinjasAPIKey) != "" ||
		strings.TrimSpace(cfg.FinnhubAPIKey) != ""
}

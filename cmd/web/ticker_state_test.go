package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"insider-earnings-tracker/internal/config"
)

func TestPreferredTickerFallsBackToCookie(t *testing.T) {
	req := httptest.NewRequest("GET", "/insiders", nil)
	req.AddCookie(&http.Cookie{
		Name:  lastTickerCookieName,
		Value: "tsm",
	})

	got := preferredTicker(req, "")
	if got != "TSM" {
		t.Fatalf("preferredTicker() = %q, want %q", got, "TSM")
	}
}

func TestPreferredTickerPrefersExplicitQuery(t *testing.T) {
	req := httptest.NewRequest("GET", "/insiders", nil)
	req.AddCookie(&http.Cookie{
		Name:  lastTickerCookieName,
		Value: "tsm",
	})

	got := preferredTicker(req, "nvda")
	if got != "NVDA" {
		t.Fatalf("preferredTicker() = %q, want %q", got, "NVDA")
	}
}

func TestHasHistoryProviderConfigured(t *testing.T) {
	tests := []struct {
		name string
		cfg  config.Config
		want bool
	}{
		{
			name: "none",
			cfg:  config.Config{},
			want: false,
		},
		{
			name: "fmp only",
			cfg:  config.Config{FMPAPIKey: "key"},
			want: true,
		},
		{
			name: "alpha only",
			cfg:  config.Config{AlphaVantageAPIKey: "key"},
			want: true,
		},
		{
			name: "twelve only",
			cfg:  config.Config{TwelveDataAPIKey: "key"},
			want: true,
		},
		{
			name: "api ninjas only",
			cfg:  config.Config{APINinjasAPIKey: "key"},
			want: true,
		},
		{
			name: "earnings api only",
			cfg:  config.Config{EarningsAPIKey: "key"},
			want: true,
		},
		{
			name: "finnhub only",
			cfg:  config.Config{FinnhubAPIKey: "key"},
			want: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := hasHistoryProviderConfigured(tt.cfg)
			if got != tt.want {
				t.Fatalf("hasHistoryProviderConfigured() = %v, want %v", got, tt.want)
			}
		})
	}
}

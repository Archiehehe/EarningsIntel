package config

import (
	"os"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	DatabasePath       string
	Port               string
	FMPAPIKey          string
	AlphaVantageAPIKey string
	TwelveDataAPIKey   string
	FinnhubAPIKey      string
	APINinjasAPIKey    string
	EarningsAPIKey     string
	SentiSenseAPIKey   string
}

func Load() Config {
	_ = godotenv.Load()

	databasePath := os.Getenv("DATABASE_PATH")
	if databasePath == "" {
		databasePath = "./data/app.db"
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	return Config{
		DatabasePath:       databasePath,
		Port:               port,
		FMPAPIKey:          os.Getenv("FMP_API_KEY"),
		AlphaVantageAPIKey: os.Getenv("ALPHA_VANTAGE_API_KEY"),
		TwelveDataAPIKey:   os.Getenv("TWELVE_DATA_API_KEY"),
		FinnhubAPIKey:      os.Getenv("FINNHUB_API_KEY"),
		APINinjasAPIKey:    strings.TrimSpace(os.Getenv("API_NINJAS_API_KEY")),
		EarningsAPIKey:     strings.TrimSpace(os.Getenv("EARNINGS_API_KEY")),
		SentiSenseAPIKey:   strings.TrimSpace(os.Getenv("SENTISENSE_API_KEY")),
	}
}

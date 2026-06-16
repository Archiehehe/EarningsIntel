package config

import "os"

type Config struct {
	DatabasePath string
	Port         string
}

func Load() Config {
	databasePath := os.Getenv("DATABASE_PATH")
	if databasePath == "" {
		databasePath = "./data/app.db"
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	return Config{
		DatabasePath: databasePath,
		Port:         port,
	}
}

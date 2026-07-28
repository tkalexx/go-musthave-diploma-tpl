package config

import (
	"flag"
	"os"
)

type Config struct {
	RunAddress           string
	DatabaseURI          string
	AccrualSystemAddress string
}

// Parse разбирает флаги командной строки и переменные окружения
func Parse() *Config {
	cfg := &Config{
		RunAddress:           envOrDefault("RUN_ADDRESS", ":8080"),
		DatabaseURI:          envOrDefault("DATABASE_URI", ""),
		AccrualSystemAddress: envOrDefault("ACCRUAL_SYSTEM_ADDRESS", ""),
	}

	flag.StringVar(&cfg.RunAddress, "a", cfg.RunAddress, "адрес и порт запуска HTTP-сервера")
	flag.StringVar(&cfg.DatabaseURI, "d", cfg.DatabaseURI, "адрес подключения к базе данных")
	flag.StringVar(&cfg.AccrualSystemAddress, "r", cfg.AccrualSystemAddress, "адрес системы расчёта начислений")
	flag.Parse()

	return cfg
}

func envOrDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

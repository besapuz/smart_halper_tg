package config

import (
	"fmt"
	"os"
	"strconv"
)

// Config содержит все конфигурационные параметры приложения
type Config struct {
	// Telegram
	TelegramToken string

	// Database
	DBHost     string
	DBPort     int
	DBUser     string
	DBPassword string
	DBName     string
	DBSSLMode  string

	// SaluteSpeech API
	SaluteSpeechURL    string
	SaluteSpeechKey    string
	SaluteSpeechSecret string

	// GigaChat API
	GigaChatURL          string
	GigaChatAuthURL      string
	GigaChatClientID     string
	GigaChatClientSecret string

	// Application
	PollingInterval int
	RunMigrations   bool
}

// Load загружает конфигурацию из переменных окружения
func Load() (*Config, error) {
	cfg := &Config{
		TelegramToken:        getEnv("TELEGRAM_TOKEN", ""),
		DBHost:               getEnv("DB_HOST", "localhost"),
		DBPort:               getEnvAsInt("DB_PORT", 5432),
		DBUser:               getEnv("DB_USER", "postgres"),
		DBPassword:           getEnv("DB_PASSWORD", ""),
		DBName:               getEnv("DB_NAME", "meeting_assistant"),
		DBSSLMode:            getEnv("DB_SSLMODE", "disable"),
		SaluteSpeechURL:      getEnv("SALUTE_SPEECH_URL", "https://api.salutespeech.ru/v1"),
		SaluteSpeechKey:      getEnv("SALUTE_SPEECH_KEY", ""),
		SaluteSpeechSecret:   getEnv("SALUTE_SPEECH_SECRET", ""),
		GigaChatURL:          getEnv("GIGACHAT_URL", "https://gigachat.devices.sberbank.ru/api/v1"),
		GigaChatAuthURL:      getEnv("GIGACHAT_AUTH_URL", "https://ngw.devices.sberbank.ru:9443/api/v2/oauth"),
		GigaChatClientID:     getEnv("GIGACHAT_CLIENT_ID", ""),
		GigaChatClientSecret: getEnv("GIGACHAT_CLIENT_SECRET", ""),
		PollingInterval:      getEnvAsInt("POLLING_INTERVAL", 5),
		RunMigrations:        getEnvAsBool("RUN_MIGRATIONS", true),
	}

	if cfg.TelegramToken == "" {
		return nil, fmt.Errorf("TELEGRAM_TOKEN is required")
	}

	return cfg, nil
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func getEnvAsInt(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		if intVal, err := strconv.Atoi(value); err == nil {
			return intVal
		}
	}
	return defaultValue
}

func getEnvAsBool(key string, defaultValue bool) bool {
	if value := os.Getenv(key); value != "" {
		if boolVal, err := strconv.ParseBool(value); err == nil {
			return boolVal
		}
	}
	return defaultValue
}

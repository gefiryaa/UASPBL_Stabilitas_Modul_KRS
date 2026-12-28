package config

import (
	"fmt"
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

type Config struct {
	AppName           string
	AppEnv            string
	Port              string
	DatabaseURL       string
	RabbitMQURL       string
	KRSQueue          string
	WorkerConcurrency int
}

func Load() (*Config, error) {
	// Membaca .env jika tersedia.
	// Jika tidak ada, gunakan environment variable sistem.
	_ = godotenv.Load()

	workerConcurrency, err := strconv.Atoi(getEnv("WORKER_CONCURRENCY", "5"))
	if err != nil || workerConcurrency < 1 {
		return nil, fmt.Errorf("WORKER_CONCURRENCY harus berupa angka minimal 1")
	}

	cfg := &Config{
		AppName:           getEnv("APP_NAME", "KRSFlow"),
		AppEnv:            getEnv("APP_ENV", "development"),
		Port:              getEnv("PORT", "3000"),
		DatabaseURL:       os.Getenv("DATABASE_URL"),
		RabbitMQURL:       os.Getenv("RABBITMQ_URL"),
		KRSQueue:          getEnv("KRS_QUEUE", "krs.submission"),
		WorkerConcurrency: workerConcurrency,
	}

	return cfg, nil
}

func getEnv(key, fallback string) string {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}

	return value
}
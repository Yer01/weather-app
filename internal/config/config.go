package config

import (
	"errors"
	"net"
	"os"
)

const (
	defaultServerHost   = "localhost"
	defaultServerPort   = "8081"
	defaultRedisAddress = "localhost:6379"
	defaultWeatherURL   = "https://weather.visualcrossing.com/VisualCrossingWebServices/rest/services/timeline"
)

type Config struct {
	APIkey       string
	ServerHost   string
	ServerPort   string
	RedisAddress string
	WeatherURL   string
}

// Load reads the configuration from environment variables. Only API_KEY is
// required, everything else falls back to a default suited for a local run.
func Load() (Config, error) {
	cfg := Config{
		APIkey:       os.Getenv("API_KEY"),
		ServerHost:   getEnv("SERVER_HOST", defaultServerHost),
		ServerPort:   getEnv("SERVER_PORT", defaultServerPort),
		RedisAddress: getEnv("REDIS_ADDR", defaultRedisAddress),
		WeatherURL:   getEnv("WEATHER_API_URL", defaultWeatherURL),
	}

	if cfg.APIkey == "" {
		return Config{}, errors.New("API_KEY is not set")
	}

	return cfg, nil
}

// ListenAddress is the host:port pair the HTTP server binds to.
func (c Config) ListenAddress() string {
	return net.JoinHostPort(c.ServerHost, c.ServerPort)
}

func getEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

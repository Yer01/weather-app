package unit

import (
	"testing"

	"github.com/Yer01/weather-app/internal/config"
)

func TestConfigLoad(t *testing.T) {
	clear := func(t *testing.T) {
		for _, name := range []string{"API_KEY", "SERVER_HOST", "SERVER_PORT", "REDIS_ADDR", "WEATHER_API_URL"} {
			t.Setenv(name, "")
		}
	}

	t.Run("API key is required", func(t *testing.T) {
		clear(t)
		if _, err := config.Load(); err == nil {
			t.Error("Load succeeded without API_KEY")
		}
	})

	t.Run("defaults", func(t *testing.T) {
		clear(t)
		t.Setenv("API_KEY", "key")

		cfg, err := config.Load()
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if cfg.ListenAddress() != "localhost:8081" || cfg.RedisAddress != "localhost:6379" || cfg.WeatherURL == "" {
			t.Errorf("unexpected defaults: %+v", cfg)
		}
	})

	t.Run("overrides", func(t *testing.T) {
		clear(t)
		t.Setenv("API_KEY", "key")
		t.Setenv("SERVER_HOST", "0.0.0.0")
		t.Setenv("SERVER_PORT", "9000")
		t.Setenv("REDIS_ADDR", "redis:6380")
		t.Setenv("WEATHER_API_URL", "http://provider")

		cfg, err := config.Load()
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if cfg.ListenAddress() != "0.0.0.0:9000" || cfg.RedisAddress != "redis:6380" || cfg.WeatherURL != "http://provider" {
			t.Errorf("unexpected config: %+v", cfg)
		}
	})
}

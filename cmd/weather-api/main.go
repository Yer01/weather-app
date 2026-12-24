package main

import (
	"errors"
	"io/fs"
	"log"
	"net/http"

	"github.com/Yer01/weather-app/internal/api/handlers"
	"github.com/Yer01/weather-app/internal/api/routes"
	"github.com/Yer01/weather-app/internal/cache"
	"github.com/Yer01/weather-app/internal/config"
	"github.com/Yer01/weather-app/internal/services"
	"github.com/joho/godotenv"
)

func main() {
	// .env is a convenience for local runs, in a container the variables are
	// set directly.
	if err := godotenv.Load(); err != nil && !errors.Is(err, fs.ErrNotExist) {
		log.Fatalf("Couldn't load .env file: %v", err)
	}

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("Invalid configuration: %v", err)
	}

	weatherCache := cache.NewCache(cfg.RedisAddress)

	weatherService := services.NewService(cfg.APIkey, cfg.WeatherURL, weatherCache)

	weatherHandler := handlers.NewHandler(weatherService, weatherCache)

	router := routes.Routes(weatherHandler)

	log.Printf("Starting server on %s...", cfg.ListenAddress())

	if err = http.ListenAndServe(cfg.ListenAddress(), router); err != nil {
		log.Fatalf("Can't launch server on %s: %v", cfg.ListenAddress(), err)
	}
}

package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strconv"

	"github.com/Yer01/weather-app/internal/services"
	"github.com/go-chi/chi/v5"
)

const (
	defaultDays = 7
	maxDays     = 15 // the provider returns a 15-day forecast
)

type Handler struct {
	service services.Service
	cache   Pinger
}

func NewHandler(service services.Service, cache Pinger) *Handler {
	return &Handler{
		service: service,
		cache:   cache,
	}
}

func (h *Handler) GetToday(w http.ResponseWriter, r *http.Request) {
	city, cityErr := pathParam(r, "city")
	country, countryErr := pathParam(r, "country")
	if err := errors.Join(cityErr, countryErr); err != nil {
		http.Error(w, "Invalid city or country", http.StatusBadRequest)
		return
	}

	days := defaultDays
	if dayInput := r.FormValue("days"); dayInput != "" {
		var err error
		if days, err = strconv.Atoi(dayInput); err != nil || days < 1 || days > maxDays {
			http.Error(w, fmt.Sprintf("days must be a number from 1 to %d", maxDays), http.StatusBadRequest)
			return
		}
	}

	data, err := h.service.GetWeather(r.Context(), city, country)
	if err != nil {
		writeServiceError(w, err)
		return
	}

	data.Days = data.Days[:min(days, len(data.Days))]

	writeJSON(w, data)
}

// writeServiceError picks the response for a service error. Details go to the
// log only, the client gets a fixed message.
func writeServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, services.ErrInvalidInput):
		http.Error(w, services.ErrInvalidInput.Error(), http.StatusBadRequest)
	case errors.Is(err, services.ErrLocationNotFound):
		http.Error(w, services.ErrLocationNotFound.Error(), http.StatusNotFound)
	case errors.Is(err, services.ErrUpstream):
		log.Printf("Problem with fetching weather data: %v", err)
		http.Error(w, services.ErrUpstream.Error(), http.StatusBadGateway)
	default:
		log.Printf("Unexpected service error: %v", err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
	}
}

func writeJSON(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json")

	if err := json.NewEncoder(w).Encode(data); err != nil {
		log.Printf("Problem with writing response: %v", err)
	}
}

// pathParam returns a decoded path parameter. chi matches routes against
// RawPath when it is set, and then the parameters are still percent-encoded.
func pathParam(r *http.Request, name string) (string, error) {
	value := chi.URLParam(r, name)
	if r.URL.RawPath == "" {
		return value, nil
	}
	return url.PathUnescape(value)
}

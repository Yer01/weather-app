package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Yer01/weather-app/internal/cache"
	"github.com/Yer01/weather-app/internal/models"
)

const (
	cacheTTL        = 12 * time.Hour
	upstreamTimeout = 10 * time.Second
)

var (
	ErrInvalidInput     = errors.New("city and country are required")
	ErrLocationNotFound = errors.New("location not found")
	ErrUpstream         = errors.New("weather provider is unavailable")
)

type Service interface {
	GetWeather(ctx context.Context, city string, country string) (models.WeatherData, error)
}

type weatherService struct {
	APIkey  string
	baseURL string
	cache   cache.Cache
	client  *http.Client
}

func NewService(APIkey string, baseURL string, cache cache.Cache) Service {
	return &weatherService{
		APIkey:  APIkey,
		baseURL: strings.TrimRight(baseURL, "/"),
		cache:   cache,
		client:  &http.Client{Timeout: upstreamTimeout},
	}
}

// GetWeather returns the forecast from the cache, or from the weather provider
// when it is not cached. The cache is optional: if it fails, the request is
// still served from the provider.
func (ws *weatherService) GetWeather(ctx context.Context, city string, country string) (models.WeatherData, error) {
	city, country = strings.TrimSpace(city), strings.TrimSpace(country)

	if city == "" || country == "" {
		return models.WeatherData{}, ErrInvalidInput
	}

	key := cacheKey(city, country)

	data, err := ws.cache.Get(ctx, key)
	if err == nil {
		return data, nil
	}

	cacheAvailable := errors.Is(err, cache.ErrMiss)
	if !cacheAvailable {
		log.Printf("Cache is unavailable, requesting the provider directly: %v", err)
	}

	data, err = ws.fetch(ctx, city, country)
	if err != nil {
		return models.WeatherData{}, err
	}

	if cacheAvailable {
		// The data is already fetched, so store it even if the client has gone.
		if err = ws.cache.Set(context.WithoutCancel(ctx), key, data, cacheTTL); err != nil {
			log.Printf("Weather data was not cached: %v", err)
		}
	}

	return data, nil
}

func (ws *weatherService) fetch(ctx context.Context, city string, country string) (models.WeatherData, error) {
	query := url.Values{
		"key":       {ws.APIkey},
		"unitGroup": {"metric"},
	}
	endpoint := fmt.Sprintf("%s/%s,%s?%s", ws.baseURL, url.PathEscape(city), url.PathEscape(country), query.Encode())

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return models.WeatherData{}, fmt.Errorf("%w: creating request: %w", ErrUpstream, withoutURL(err))
	}

	req.Header.Set("Accept", "application/json")

	res, err := ws.client.Do(req)
	if err != nil {
		return models.WeatherData{}, fmt.Errorf("%w: %w", ErrUpstream, withoutURL(err))
	}
	defer res.Body.Close()

	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusBadRequest:
		// Location is the only part of the request that comes from the user, so
		// it is what the provider rejects. It doesn't reject every unknown place,
		// see WeatherData.ResolvedAddress.
		return models.WeatherData{}, ErrLocationNotFound
	default:
		return models.WeatherData{}, fmt.Errorf("%w: unexpected status %s", ErrUpstream, res.Status)
	}

	var data models.WeatherData

	if err = json.NewDecoder(res.Body).Decode(&data); err != nil {
		return models.WeatherData{}, fmt.Errorf("%w: decoding response: %w", ErrUpstream, err)
	}

	if len(data.Days) == 0 {
		return models.WeatherData{}, fmt.Errorf("%w: response has no days", ErrUpstream)
	}

	return data, nil
}

// withoutURL drops the request URL that net/http puts into its errors, because
// the URL contains the API key.
func withoutURL(err error) error {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return urlErr.Err
	}
	return err
}

// cacheKey escapes both parts so that different locations never share a key.
// Bump the version when WeatherData changes, so that old entries are not used.
func cacheKey(city string, country string) string {
	return fmt.Sprintf("weather:v2:metric:%s:%s",
		url.QueryEscape(strings.ToLower(country)), url.QueryEscape(strings.ToLower(city)))
}

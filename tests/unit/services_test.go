package unit

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Yer01/weather-app/internal/cache"
	"github.com/Yer01/weather-app/internal/models"
	"github.com/Yer01/weather-app/internal/services"
)

const apiKey = "secret-api-key"

const validBody = `{"address":"Almaty,Kazakhstan","resolvedAddress":"Matched place","timezone":"Asia/Almaty","days":[{"datetime":"2026-01-15","temp":-5.2}]}`

// fakeCache is an in-memory cache.Cache whose calls can be made to fail.
type fakeCache struct {
	data   map[string]models.WeatherData
	ttl    time.Duration
	getErr error
	setErr error
	sets   int
}

func newFakeCache() *fakeCache {
	return &fakeCache{data: map[string]models.WeatherData{}}
}

func (c *fakeCache) Get(_ context.Context, key string) (models.WeatherData, error) {
	if c.getErr != nil {
		return models.WeatherData{}, c.getErr
	}
	data, ok := c.data[key]
	if !ok {
		return models.WeatherData{}, cache.ErrMiss
	}
	return data, nil
}

func (c *fakeCache) Set(ctx context.Context, key string, data models.WeatherData, ttl time.Duration) error {
	c.sets++
	if c.setErr != nil {
		return c.setErr
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	c.data[key] = data
	c.ttl = ttl
	return nil
}

func (c *fakeCache) Ping(context.Context) error { return c.getErr }

// newProvider starts a fake weather provider and records the requests it gets.
func newProvider(t *testing.T, status int, body string) (*httptest.Server, *[]*http.Request) {
	t.Helper()

	var requests []*http.Request
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)

	return server, &requests
}

func TestGetWeatherCacheMissFetchesAndCaches(t *testing.T) {
	provider, requests := newProvider(t, http.StatusOK, validBody)
	c := newFakeCache()
	service := services.NewService(apiKey, provider.URL, c)

	for range 2 {
		data, err := service.GetWeather(context.Background(), "Almaty", "Kazakhstan")
		if err != nil {
			t.Fatalf("GetWeather: %v", err)
		}
		if data.ResolvedAddress != "Matched place" || data.TimeZone != "Asia/Almaty" || len(data.Days) != 1 || data.Days[0].Temp != -5.2 {
			t.Fatalf("unexpected data: %+v", data)
		}
	}

	if len(*requests) != 1 {
		t.Errorf("provider got %d requests, want 1: the second call must hit the cache", len(*requests))
	}
	if c.ttl != 12*time.Hour {
		t.Errorf("cache TTL = %v, want 12h", c.ttl)
	}

	query := (*requests)[0].URL.Query()
	if query.Get("key") != apiKey || query.Get("unitGroup") != "metric" {
		t.Errorf("unexpected provider query: %v", query)
	}
}

func TestGetWeatherWorksWithoutCache(t *testing.T) {
	t.Run("read fails", func(t *testing.T) {
		provider, _ := newProvider(t, http.StatusOK, validBody)
		c := newFakeCache()
		c.getErr = errors.New("connection refused")

		if _, err := services.NewService(apiKey, provider.URL, c).GetWeather(context.Background(), "Almaty", "Kazakhstan"); err != nil {
			t.Fatalf("GetWeather: %v", err)
		}
		if c.sets != 0 {
			t.Error("tried to write to a cache that is known to be unavailable")
		}
	})

	t.Run("write fails", func(t *testing.T) {
		provider, _ := newProvider(t, http.StatusOK, validBody)
		c := newFakeCache()
		c.setErr = errors.New("connection refused")

		if _, err := services.NewService(apiKey, provider.URL, c).GetWeather(context.Background(), "Almaty", "Kazakhstan"); err != nil {
			t.Fatalf("GetWeather: %v", err)
		}
	})
}

func TestGetWeatherInvalidInput(t *testing.T) {
	provider, requests := newProvider(t, http.StatusOK, validBody)
	service := services.NewService(apiKey, provider.URL, newFakeCache())

	for _, input := range [][2]string{{"", "Kazakhstan"}, {"Almaty", ""}, {"  ", "Kazakhstan"}} {
		if _, err := service.GetWeather(context.Background(), input[0], input[1]); !errors.Is(err, services.ErrInvalidInput) {
			t.Errorf("GetWeather(%q, %q) error = %v, want ErrInvalidInput", input[0], input[1], err)
		}
	}
	if len(*requests) != 0 {
		t.Errorf("provider got %d requests, want 0", len(*requests))
	}
}

func TestGetWeatherProviderErrors(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
		want   error
	}{
		{"unknown location", http.StatusBadRequest, "Bad API Request:Invalid location parameter value.", services.ErrLocationNotFound},
		{"wrong key", http.StatusUnauthorized, "No account found", services.ErrUpstream},
		{"quota exceeded", http.StatusTooManyRequests, "Maximum daily cost exceeded", services.ErrUpstream},
		{"server error", http.StatusInternalServerError, "", services.ErrUpstream},
		{"not JSON", http.StatusOK, "<html>", services.ErrUpstream},
		{"no days", http.StatusOK, "{}", services.ErrUpstream},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			provider, _ := newProvider(t, tt.status, tt.body)
			c := newFakeCache()

			_, err := services.NewService(apiKey, provider.URL, c).GetWeather(context.Background(), "Almaty", "Kazakhstan")
			if !errors.Is(err, tt.want) {
				t.Errorf("error = %v, want %v", err, tt.want)
			}
			if c.sets != 0 {
				t.Error("a failed response was cached")
			}
		})
	}
}

func TestGetWeatherErrorDoesNotExposeAPIKey(t *testing.T) {
	provider, _ := newProvider(t, http.StatusOK, validBody)
	provider.Close()

	for name, baseURL := range map[string]string{
		"provider is down": provider.URL,
		"invalid base URL": "http://bad host",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := services.NewService(apiKey, baseURL, newFakeCache()).GetWeather(context.Background(), "Almaty", "Kazakhstan")
			if !errors.Is(err, services.ErrUpstream) {
				t.Fatalf("error = %v, want ErrUpstream", err)
			}
			if strings.Contains(err.Error(), apiKey) {
				t.Errorf("error exposes the API key: %v", err)
			}
		})
	}
}

func TestGetWeatherEscapesLocation(t *testing.T) {
	provider, requests := newProvider(t, http.StatusOK, validBody)
	service := services.NewService(apiKey, provider.URL+"/", newFakeCache())

	tests := map[[2]string]string{
		{"New York", "USA"}:               "/New%20York,USA",
		{"Алматы", "KZ"}:                  "/%D0%90%D0%BB%D0%BC%D0%B0%D1%82%D1%8B,KZ",
		{"x?key=other&unitGroup=us", "y"}: "/x%3Fkey=other&unitGroup=us,y",
		{"a/2020-01-01", "b"}:             "/a%2F2020-01-01,b",
	}

	for input, want := range tests {
		*requests = nil
		if _, err := service.GetWeather(context.Background(), input[0], input[1]); err != nil {
			t.Fatalf("GetWeather(%q): %v", input, err)
		}
		got := (*requests)[0].URL
		if got.EscapedPath() != want {
			t.Errorf("path for %q = %s, want %s", input, got.EscapedPath(), want)
		}
		if keys := got.Query()["key"]; len(keys) != 1 || keys[0] != apiKey {
			t.Errorf("key for %q = %v, want only the configured one", input, keys)
		}
	}
}

func TestGetWeatherCacheKeys(t *testing.T) {
	provider, requests := newProvider(t, http.StatusOK, validBody)
	service := services.NewService(apiKey, provider.URL, newFakeCache())

	calls := []struct {
		city, country string
		wantRequests  int
	}{
		{"ab", "c", 1},
		{"a", "bc", 2}, // must not share a key with "ab" + "c"
		{"a:b", "c", 3},
		{"a", "c:b", 4},
		{" AB ", "C", 4}, // same location as the first one
	}

	for _, call := range calls {
		if _, err := service.GetWeather(context.Background(), call.city, call.country); err != nil {
			t.Fatalf("GetWeather(%q, %q): %v", call.city, call.country, err)
		}
		if len(*requests) != call.wantRequests {
			t.Errorf("after (%q, %q): %d provider requests, want %d", call.city, call.country, len(*requests), call.wantRequests)
		}
	}
}

package integration

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Yer01/weather-app/internal/api/handlers"
	"github.com/Yer01/weather-app/internal/api/routes"
	"github.com/Yer01/weather-app/internal/cache"
	"github.com/Yer01/weather-app/internal/models"
	"github.com/Yer01/weather-app/internal/services"
	"github.com/alicebob/miniredis/v2"
)

const apiKey = "secret-api-key"

// app is the whole service wired like in main, with an in-process Redis and a
// fake weather provider that knows every location except "Nowhere".
type app struct {
	url      string
	redis    *miniredis.Miniredis
	provider *httptest.Server
	requests atomic.Int32
	lastPath atomic.Value
}

func newApp(t *testing.T) *app {
	t.Helper()

	a := &app{redis: miniredis.RunT(t)}

	a.provider = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.requests.Add(1)
		a.lastPath.Store(r.URL.Path)

		if strings.HasPrefix(r.URL.Path, "/Nowhere,") {
			http.Error(w, "Bad API Request:Invalid location parameter value.", http.StatusBadRequest)
			return
		}

		data := models.WeatherData{Address: strings.TrimPrefix(r.URL.Path, "/"), TimeZone: "Asia/Almaty", TZOffset: 5}
		for i := range 15 {
			data.Days = append(data.Days, models.Day{Datetime: fmt.Sprintf("2026-01-%02d", i+1), Temp: float64(-i)})
		}
		_ = json.NewEncoder(w).Encode(data)
	}))
	t.Cleanup(a.provider.Close)

	weatherCache := cache.NewCache(a.redis.Addr())
	service := services.NewService(apiKey, a.provider.URL, weatherCache)
	server := httptest.NewServer(routes.Routes(handlers.NewHandler(service, weatherCache)))
	t.Cleanup(server.Close)
	a.url = server.URL

	return a
}

func (a *app) get(t *testing.T, path string) (int, string) {
	t.Helper()

	res, err := http.Get(a.url + path)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	defer res.Body.Close()

	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	return res.StatusCode, string(body)
}

func (a *app) getReport(t *testing.T, path string) models.WeatherData {
	t.Helper()

	status, body := a.get(t, path)
	if status != http.StatusOK {
		t.Fatalf("GET %s = %d %s, want 200", path, status, body)
	}

	var data models.WeatherData
	if err := json.Unmarshal([]byte(body), &data); err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	return data
}

func TestReportDays(t *testing.T) {
	t.Parallel()

	a := newApp(t)

	for query, want := range map[string]int{"": 7, "?days=1": 1, "?days=14": 14, "?days=15": 15} {
		if got := len(a.getReport(t, "/report/Kazakhstan/Almaty"+query).Days); got != want {
			t.Errorf("%q returned %d days, want %d", query, got, want)
		}
	}
}

func TestReportInvalidDays(t *testing.T) {
	t.Parallel()

	a := newApp(t)

	for _, days := range []string{"0", "-1", "16", "abc", "1.5"} {
		if status, body := a.get(t, "/report/Kazakhstan/Almaty?days="+days); status != http.StatusBadRequest {
			t.Errorf("days=%s returned %d %s, want 400", days, status, body)
		}
	}
	if got := a.requests.Load(); got != 0 {
		t.Errorf("provider got %d requests for invalid input, want 0", got)
	}
}

func TestReportIsCachedFor12Hours(t *testing.T) {
	t.Parallel()

	a := newApp(t)

	a.getReport(t, "/report/Kazakhstan/Almaty?days=3")
	a.redis.FastForward(12*time.Hour - time.Minute)

	// A shorter first request must not limit what is available later.
	if got := len(a.getReport(t, "/report/Kazakhstan/Almaty?days=15").Days); got != 15 {
		t.Errorf("cached report has %d days, want 15", got)
	}
	if got := a.requests.Load(); got != 1 {
		t.Errorf("provider got %d requests before expiration, want 1", got)
	}

	a.redis.FastForward(time.Minute)
	a.getReport(t, "/report/Kazakhstan/Almaty")
	if got := a.requests.Load(); got != 2 {
		t.Errorf("provider got %d requests after expiration, want 2", got)
	}
}

func TestReportWithoutRedis(t *testing.T) {
	t.Parallel()

	a := newApp(t)
	a.redis.Close()

	a.getReport(t, "/report/Kazakhstan/Almaty")
}

func TestReportUnknownLocation(t *testing.T) {
	t.Parallel()

	a := newApp(t)

	if status, body := a.get(t, "/report/Kazakhstan/Nowhere"); status != http.StatusNotFound {
		t.Errorf("got %d %s, want 404", status, body)
	}
}

func TestReportProviderDown(t *testing.T) {
	t.Parallel()

	a := newApp(t)
	a.provider.Close()

	status, body := a.get(t, "/report/Kazakhstan/Almaty")
	if status != http.StatusBadGateway {
		t.Errorf("got %d, want 502", status)
	}
	if strings.Contains(body, apiKey) || strings.Contains(body, "http") {
		t.Errorf("response exposes request details: %s", body)
	}
}

func TestReportDecodesLocationOnce(t *testing.T) {
	t.Parallel()

	a := newApp(t)

	for path, want := range map[string]string{
		"/report/USA/New%20York":                    "/New York,USA",
		"/report/KZ/%D0%9E%D1%80%D0%B0%D0%BB":       "/Орал,KZ",
		"/report/KZ/%d0%90%d0%ba%d1%82%d0%b0%d1%83": "/Актау,KZ", // lowercase hex makes net/http set RawPath
		"/report/USA/Winston%2FSalem":               "/Winston/Salem,USA",
	} {
		a.getReport(t, path)
		if got := a.lastPath.Load(); got != want {
			t.Errorf("%s was requested from the provider as %q, want %q", path, got, want)
		}
	}
}

func TestHealth(t *testing.T) {
	t.Parallel()

	a := newApp(t)

	if status, body := a.get(t, "/health"); status != http.StatusOK || strings.TrimSpace(body) != `{"status":"ok","cache":"ok"}` {
		t.Errorf("with Redis: got %d %s", status, body)
	}

	a.redis.Close()

	if status, body := a.get(t, "/health"); status != http.StatusOK || strings.TrimSpace(body) != `{"status":"ok","cache":"unavailable"}` {
		t.Errorf("without Redis: got %d %s", status, body)
	}
}

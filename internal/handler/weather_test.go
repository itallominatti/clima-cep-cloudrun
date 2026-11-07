package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/itallominatti/clima-cep-cloudrun/internal/cep"
	"github.com/itallominatti/clima-cep-cloudrun/internal/weather"
)

type fakeLocations struct {
	loc   cep.Location
	err   error
	calls int
}

func (f *fakeLocations) Lookup(context.Context, string) (cep.Location, error) {
	f.calls++
	return f.loc, f.err
}

type fakeWeather struct {
	// responses por consulta; consultas ausentes devolvem ErrLocationNotFound
	byQuery map[string]float64
	err     error
	queries []string
}

func (f *fakeWeather) CurrentCelsius(_ context.Context, q string) (float64, error) {
	f.queries = append(f.queries, q)
	if f.err != nil {
		return 0, f.err
	}
	if c, ok := f.byQuery[q]; ok {
		return c, nil
	}
	return 0, weather.ErrLocationNotFound
}

var spLocation = cep.Location{City: "São Paulo", State: "São Paulo", UF: "SP"}

func do(t *testing.T, h http.Handler, target string) (*http.Response, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	res := rec.Result()
	b, _ := io.ReadAll(res.Body)
	return res, string(b)
}

func newRouter(loc LocationFinder, w WeatherProvider) http.Handler {
	return NewRouter(NewWeatherHandler(loc, w, slog.New(slog.NewTextHandler(io.Discard, nil))))
}

func TestWeatherSuccess(t *testing.T) {
	for _, target := range []string{"/weather/01001000", "/weather?cep=01001000", "/?cep=01001000"} {
		t.Run(target, func(t *testing.T) {
			w := &fakeWeather{byQuery: map[string]float64{"São Paulo, São Paulo, Brazil": 28.5}}
			res, body := do(t, newRouter(&fakeLocations{loc: spLocation}, w), target)

			if res.StatusCode != http.StatusOK {
				t.Fatalf("status = %d, body = %s", res.StatusCode, body)
			}
			if ct := res.Header.Get("Content-Type"); ct != "application/json" {
				t.Errorf("content-type = %q", ct)
			}
			var got map[string]float64
			if err := json.Unmarshal([]byte(body), &got); err != nil {
				t.Fatalf("invalid json %q: %v", body, err)
			}
			want := map[string]float64{"temp_C": 28.5, "temp_F": 83.3, "temp_K": 301.5}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("body = %v, want %v", got, want)
			}
		})
	}
}

func TestWeatherInvalidZipcode(t *testing.T) {
	for _, zip := range []string{"123", "123456789", "0100100a", "01001-000", "abcdefgh"} {
		t.Run(zip, func(t *testing.T) {
			locs := &fakeLocations{loc: spLocation}
			res, body := do(t, newRouter(locs, &fakeWeather{}), "/weather/"+zip)

			if res.StatusCode != http.StatusUnprocessableEntity {
				t.Errorf("status = %d, want 422", res.StatusCode)
			}
			if body != "invalid zipcode" {
				t.Errorf("body = %q, want %q", body, "invalid zipcode")
			}
			if locs.calls != 0 {
				t.Error("ViaCEP should not be called for an invalid zipcode")
			}
		})
	}
}

func TestWeatherMissingZipcode(t *testing.T) {
	res, body := do(t, newRouter(&fakeLocations{}, &fakeWeather{}), "/weather")
	if res.StatusCode != http.StatusUnprocessableEntity || body != "invalid zipcode" {
		t.Errorf("got %d %q, want 422 invalid zipcode", res.StatusCode, body)
	}
}

func TestWeatherZipcodeNotFound(t *testing.T) {
	res, body := do(t, newRouter(&fakeLocations{err: cep.ErrZipcodeNotFound}, &fakeWeather{}), "/weather/99999999")
	if res.StatusCode != http.StatusNotFound {
		t.Errorf("status = %d, want 404", res.StatusCode)
	}
	if body != "can not find zipcode" {
		t.Errorf("body = %q, want %q", body, "can not find zipcode")
	}
}

func TestWeatherFallsBackToLessSpecificQueries(t *testing.T) {
	w := &fakeWeather{byQuery: map[string]float64{"São Paulo, SP, Brazil": 20}}
	res, _ := do(t, newRouter(&fakeLocations{loc: spLocation}, w), "/weather/01001000")

	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", res.StatusCode)
	}
	want := []string{"São Paulo, São Paulo, Brazil", "São Paulo, SP, Brazil"}
	if !reflect.DeepEqual(w.queries, want) {
		t.Errorf("queries = %v, want %v", w.queries, want)
	}
}

func TestWeatherCityUnknownToProvider(t *testing.T) {
	w := &fakeWeather{byQuery: map[string]float64{}}
	res, body := do(t, newRouter(&fakeLocations{loc: spLocation}, w), "/weather/01001000")

	if res.StatusCode != http.StatusNotFound || body != "can not find zipcode" {
		t.Errorf("got %d %q, want 404 can not find zipcode", res.StatusCode, body)
	}
	if len(w.queries) != 3 {
		t.Errorf("expected 3 attempts, got %v", w.queries)
	}
}

func TestWeatherUpstreamFailures(t *testing.T) {
	tests := map[string]struct {
		locs *fakeLocations
		w    *fakeWeather
	}{
		"viacep fora do ar":     {&fakeLocations{err: errors.New("dial tcp: timeout")}, &fakeWeather{}},
		"weatherapi fora do ar": {&fakeLocations{loc: spLocation}, &fakeWeather{err: errors.New("status 503")}},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			res, body := do(t, newRouter(tt.locs, tt.w), "/weather/01001000")
			if res.StatusCode != http.StatusInternalServerError {
				t.Errorf("status = %d, want 500", res.StatusCode)
			}
			if strings.Contains(body, "timeout") || strings.Contains(body, "503") {
				t.Errorf("internal error details leaked: %q", body)
			}
		})
	}
}

func TestHealthz(t *testing.T) {
	res, body := do(t, newRouter(&fakeLocations{}, &fakeWeather{}), "/healthz")
	if res.StatusCode != http.StatusOK || body != "ok" {
		t.Errorf("got %d %q", res.StatusCode, body)
	}
}

func TestMethodNotAllowed(t *testing.T) {
	rec := httptest.NewRecorder()
	newRouter(&fakeLocations{}, &fakeWeather{}).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/weather/01001000", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("status = %d, want 405", rec.Code)
	}
}

package weather

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestCurrentCelsiusSuccess(t *testing.T) {
	var got url.Values
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		got = r.URL.Query()
		_, _ = w.Write([]byte(`{"location":{"name":"Sao Paulo"},"current":{"temp_c":28.5,"temp_f":83.3}}`))
	}))
	defer srv.Close()

	c, err := NewWeatherAPIClient(srv.URL, "secret", srv.Client()).CurrentCelsius(context.Background(), "São Paulo, São Paulo, Brazil")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if c != 28.5 {
		t.Errorf("temp = %v, want 28.5", c)
	}
	if path != "/v1/current.json" {
		t.Errorf("path = %q", path)
	}
	if got.Get("key") != "secret" || got.Get("q") != "São Paulo, São Paulo, Brazil" || got.Get("aqi") != "no" {
		t.Errorf("query = %v", got)
	}
}

func TestCurrentCelsiusLocationNotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"code":1006,"message":"No matching location found."}}`))
	}))
	defer srv.Close()

	_, err := NewWeatherAPIClient(srv.URL, "k", srv.Client()).CurrentCelsius(context.Background(), "Nowhere")
	if !errors.Is(err, ErrLocationNotFound) {
		t.Fatalf("err = %v, want ErrLocationNotFound", err)
	}
}

func TestCurrentCelsiusUpstreamErrors(t *testing.T) {
	tests := map[string]struct {
		status int
		body   string
	}{
		"chave inválida":  {http.StatusUnauthorized, `{"error":{"code":2006,"message":"API key is invalid."}}`},
		"erro interno":    {http.StatusInternalServerError, `oops`},
		"json inválido":   {http.StatusOK, `{not json`},
		"sem bloco atual": {http.StatusOK, `{"location":{}}`},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			}))
			defer srv.Close()

			_, err := NewWeatherAPIClient(srv.URL, "k", srv.Client()).CurrentCelsius(context.Background(), "X")
			if err == nil || errors.Is(err, ErrLocationNotFound) {
				t.Fatalf("err = %v, want generic error", err)
			}
		})
	}
}

func TestCurrentCelsiusDoesNotLeakAPIKey(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	srv.Close() // conexão recusada força um *url.Error

	_, err := NewWeatherAPIClient(srv.URL, "super-secret-key", nil).CurrentCelsius(context.Background(), "X")
	if err == nil {
		t.Fatal("expected error")
	}
	if strings.Contains(err.Error(), "super-secret-key") {
		t.Fatalf("error leaks API key: %v", err)
	}
}

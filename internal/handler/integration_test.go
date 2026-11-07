//go:build integration

package handler

import (
	"encoding/json"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/itallominatti/clima-cep-cloudrun/internal/cep"
	"github.com/itallominatti/clima-cep-cloudrun/internal/weather"
)

// Testes contra o ViaCEP e a WeatherAPI reais.
// Rode com: WEATHER_API_KEY=... go test -tags=integration ./...
func TestIntegrationRealAPIs(t *testing.T) {
	key := os.Getenv("WEATHER_API_KEY")
	if key == "" {
		t.Skip("WEATHER_API_KEY not set")
	}
	client := &http.Client{Timeout: 10 * time.Second}
	router := NewRouter(NewWeatherHandler(
		cep.NewViaCEPClient("", client),
		weather.NewWeatherAPIClient("", key, client),
		nil,
	))

	t.Run("sucesso", func(t *testing.T) {
		res, body := do(t, router, "/weather/01001000")
		if res.StatusCode != http.StatusOK {
			t.Fatalf("status = %d, body = %s", res.StatusCode, body)
		}
		var got map[string]float64
		if err := json.Unmarshal([]byte(body), &got); err != nil {
			t.Fatalf("invalid json %q: %v", body, err)
		}
		for _, k := range []string{"temp_C", "temp_F", "temp_K"} {
			if _, ok := got[k]; !ok {
				t.Errorf("missing %s in %s", k, body)
			}
		}
		t.Logf("01001000 → %s", body)
	})

	t.Run("cep inexistente", func(t *testing.T) {
		res, body := do(t, router, "/weather/99999999")
		if res.StatusCode != http.StatusNotFound || body != "can not find zipcode" {
			t.Errorf("got %d %q", res.StatusCode, body)
		}
	})
}

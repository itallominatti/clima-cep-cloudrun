// Package weather consulta a temperatura atual de uma localização na WeatherAPI.
package weather

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// DefaultWeatherAPIBaseURL é o endereço público da WeatherAPI.
const DefaultWeatherAPIBaseURL = "https://api.weatherapi.com"

// ErrLocationNotFound indica que a WeatherAPI não reconheceu a localização.
var ErrLocationNotFound = errors.New("weather location not found")

// codeNoMatchingLocation é o código de erro da WeatherAPI para "No matching location found".
const codeNoMatchingLocation = 1006

// WeatherAPIClient consulta a WeatherAPI (https://www.weatherapi.com).
type WeatherAPIClient struct {
	baseURL    string
	apiKey     string
	httpClient *http.Client
}

// NewWeatherAPIClient cria um cliente da WeatherAPI. baseURL vazio usa o endereço público.
func NewWeatherAPIClient(baseURL, apiKey string, httpClient *http.Client) *WeatherAPIClient {
	if baseURL == "" {
		baseURL = DefaultWeatherAPIBaseURL
	}
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	return &WeatherAPIClient{baseURL: strings.TrimRight(baseURL, "/"), apiKey: apiKey, httpClient: httpClient}
}

type currentResponse struct {
	Current *struct {
		TempC float64 `json:"temp_c"`
	} `json:"current"`
}

type errorResponse struct {
	Error struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// CurrentCelsius devolve a temperatura atual, em Celsius, da localização informada.
func (c *WeatherAPIClient) CurrentCelsius(ctx context.Context, location string) (float64, error) {
	q := url.Values{}
	q.Set("key", c.apiKey)
	q.Set("q", location)
	q.Set("aqi", "no")

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/v1/current.json?"+q.Encode(), nil)
	if err != nil {
		return 0, fmt.Errorf("weatherapi: build request: %w", err)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		// *url.Error carrega a URL completa, que contém a chave da API: nunca a propagamos.
		var uerr *url.Error
		if errors.As(err, &uerr) {
			err = uerr.Err
		}
		return 0, fmt.Errorf("weatherapi: request: %w", err)
	}
	defer resp.Body.Close()

	body := io.LimitReader(resp.Body, 1<<20)

	if resp.StatusCode != http.StatusOK {
		var e errorResponse
		if json.NewDecoder(body).Decode(&e) == nil && e.Error.Code == codeNoMatchingLocation {
			return 0, ErrLocationNotFound
		}
		return 0, fmt.Errorf("weatherapi: unexpected status %d (code %d: %s)", resp.StatusCode, e.Error.Code, e.Error.Message)
	}

	var out currentResponse
	if err := json.NewDecoder(body).Decode(&out); err != nil {
		return 0, fmt.Errorf("weatherapi: decode response: %w", err)
	}
	if out.Current == nil {
		return 0, errors.New("weatherapi: response without current conditions")
	}
	return out.Current.TempC, nil
}

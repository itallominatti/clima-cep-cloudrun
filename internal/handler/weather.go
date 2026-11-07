// Package handler expõe a API HTTP de clima por CEP.
package handler

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/itallominatti/clima-cep-cloudrun/internal/cep"
	"github.com/itallominatti/clima-cep-cloudrun/internal/temperature"
	"github.com/itallominatti/clima-cep-cloudrun/internal/weather"
)

// LocationFinder resolve a localização de um CEP.
type LocationFinder interface {
	Lookup(ctx context.Context, cep string) (cep.Location, error)
}

// WeatherProvider devolve a temperatura atual, em Celsius, de uma localização.
type WeatherProvider interface {
	CurrentCelsius(ctx context.Context, location string) (float64, error)
}

// WeatherHandler atende GET /weather/{cep}.
type WeatherHandler struct {
	locations LocationFinder
	weather   WeatherProvider
	logger    *slog.Logger
}

// NewWeatherHandler cria o handler. logger nil usa slog.Default().
func NewWeatherHandler(locations LocationFinder, weather WeatherProvider, logger *slog.Logger) *WeatherHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &WeatherHandler{locations: locations, weather: weather, logger: logger}
}

// NewRouter monta as rotas da aplicação.
//
//	GET /weather/{cep}   rota principal
//	GET /weather?cep=    mesma consulta via query string
//	GET /?cep=           atalho na raiz
//	GET /healthz         health check
func NewRouter(h *WeatherHandler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /weather/{cep}", h.ServeHTTP)
	mux.HandleFunc("GET /weather", h.ServeHTTP)
	mux.HandleFunc("GET /{$}", h.ServeHTTP)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeText(w, http.StatusOK, "ok")
	})
	return mux
}

func (h *WeatherHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	zip := r.PathValue("cep")
	if zip == "" {
		zip = r.URL.Query().Get("cep")
	}

	if !cep.IsValid(zip) {
		writeText(w, http.StatusUnprocessableEntity, cep.ErrInvalidZipcode.Error())
		return
	}

	ctx := r.Context()

	loc, err := h.locations.Lookup(ctx, zip)
	switch {
	case errors.Is(err, cep.ErrInvalidZipcode):
		writeText(w, http.StatusUnprocessableEntity, cep.ErrInvalidZipcode.Error())
		return
	case errors.Is(err, cep.ErrZipcodeNotFound):
		writeText(w, http.StatusNotFound, cep.ErrZipcodeNotFound.Error())
		return
	case err != nil:
		h.logger.ErrorContext(ctx, "zipcode lookup failed", "cep", zip, "error", err)
		writeText(w, http.StatusInternalServerError, "internal server error")
		return
	}

	celsius, err := h.currentCelsius(ctx, loc)
	switch {
	case errors.Is(err, weather.ErrLocationNotFound):
		// O CEP existe, mas a cidade dele não tem correspondência no provedor de clima.
		h.logger.WarnContext(ctx, "weather location not found", "cep", zip, "city", loc.City, "uf", loc.UF)
		writeText(w, http.StatusNotFound, cep.ErrZipcodeNotFound.Error())
		return
	case err != nil:
		h.logger.ErrorContext(ctx, "weather lookup failed", "cep", zip, "city", loc.City, "error", err)
		writeText(w, http.StatusInternalServerError, "internal server error")
		return
	}

	writeJSON(w, http.StatusOK, temperature.FromCelsius(celsius))
}

// currentCelsius tenta da consulta mais específica para a mais genérica, sempre
// ancorada no Brasil para não cair numa cidade homônima de outro país.
func (h *WeatherHandler) currentCelsius(ctx context.Context, loc cep.Location) (float64, error) {
	var lastErr error
	for _, q := range weatherQueries(loc) {
		c, err := h.weather.CurrentCelsius(ctx, q)
		if err == nil {
			return c, nil
		}
		if !errors.Is(err, weather.ErrLocationNotFound) {
			return 0, err
		}
		lastErr = err
	}
	return 0, lastErr
}

func weatherQueries(loc cep.Location) []string {
	var qs []string
	seen := map[string]bool{}
	add := func(parts ...string) {
		var nonEmpty []string
		for _, p := range parts {
			if p = strings.TrimSpace(p); p != "" {
				nonEmpty = append(nonEmpty, p)
			}
		}
		q := strings.Join(nonEmpty, ", ")
		if !seen[q] {
			seen[q] = true
			qs = append(qs, q)
		}
	}
	if loc.State != "" {
		add(loc.City, loc.State, "Brazil")
	}
	add(loc.City, loc.UF, "Brazil")
	add(loc.City, "Brazil")
	return qs
}

func writeText(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(msg))
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// Package cep valida CEPs e resolve a localização correspondente via ViaCEP.
package cep

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

var (
	// ErrInvalidZipcode indica um CEP fora do formato de 8 dígitos.
	ErrInvalidZipcode = errors.New("invalid zipcode")
	// ErrZipcodeNotFound indica um CEP bem formado, mas inexistente.
	ErrZipcodeNotFound = errors.New("can not find zipcode")
)

// DefaultViaCEPBaseURL é o endereço público do ViaCEP.
const DefaultViaCEPBaseURL = "https://viacep.com.br"

// Location é a localização resolvida a partir de um CEP.
type Location struct {
	City  string
	State string // nome do estado por extenso (ex.: "São Paulo"); pode vir vazio
	UF    string // sigla do estado (ex.: "SP")
}

// IsValid informa se o CEP tem exatamente 8 dígitos numéricos.
func IsValid(cep string) bool {
	if len(cep) != 8 {
		return false
	}
	for i := 0; i < len(cep); i++ {
		if cep[i] < '0' || cep[i] > '9' {
			return false
		}
	}
	return true
}

// ViaCEPClient consulta a API do ViaCEP.
type ViaCEPClient struct {
	baseURL    string
	httpClient *http.Client
}

// NewViaCEPClient cria um cliente do ViaCEP. baseURL vazio usa o endereço público.
func NewViaCEPClient(baseURL string, httpClient *http.Client) *ViaCEPClient {
	if baseURL == "" {
		baseURL = DefaultViaCEPBaseURL
	}
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	return &ViaCEPClient{baseURL: strings.TrimRight(baseURL, "/"), httpClient: httpClient}
}

type viaCEPResponse struct {
	Localidade string `json:"localidade"`
	UF         string `json:"uf"`
	Estado     string `json:"estado"`
	// O ViaCEP já devolveu "erro" como booleano (true) e hoje devolve como
	// string ("true"); aceitamos os dois formatos.
	Erro any `json:"erro"`
}

// Lookup resolve a localização de um CEP.
func (c *ViaCEPClient) Lookup(ctx context.Context, cep string) (Location, error) {
	if !IsValid(cep) {
		return Location{}, ErrInvalidZipcode
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s/ws/%s/json/", c.baseURL, cep), nil)
	if err != nil {
		return Location{}, fmt.Errorf("viacep: build request: %w", err)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return Location{}, fmt.Errorf("viacep: request: %w", err)
	}
	defer resp.Body.Close()

	switch {
	case resp.StatusCode == http.StatusBadRequest:
		return Location{}, ErrInvalidZipcode
	case resp.StatusCode == http.StatusNotFound:
		return Location{}, ErrZipcodeNotFound
	case resp.StatusCode != http.StatusOK:
		return Location{}, fmt.Errorf("viacep: unexpected status %d", resp.StatusCode)
	}

	var body viaCEPResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&body); err != nil {
		return Location{}, fmt.Errorf("viacep: decode response: %w", err)
	}
	if isTruthy(body.Erro) || strings.TrimSpace(body.Localidade) == "" {
		return Location{}, ErrZipcodeNotFound
	}

	return Location{City: body.Localidade, State: body.Estado, UF: body.UF}, nil
}

func isTruthy(v any) bool {
	switch t := v.(type) {
	case bool:
		return t
	case string:
		return strings.EqualFold(t, "true")
	default:
		return false
	}
}

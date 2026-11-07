// Package temperature converte temperaturas a partir de graus Celsius.
package temperature

import "math"

// Temperature é a resposta de sucesso da API.
type Temperature struct {
	Celsius    float64 `json:"temp_C"`
	Fahrenheit float64 `json:"temp_F"`
	Kelvin     float64 `json:"temp_K"`
}

// CelsiusToFahrenheit aplica F = C × 1.8 + 32.
func CelsiusToFahrenheit(c float64) float64 {
	return c*1.8 + 32
}

// CelsiusToKelvin aplica K = C + 273, conforme a fórmula do enunciado.
func CelsiusToKelvin(c float64) float64 {
	return c + 273
}

// FromCelsius monta as três escalas, arredondadas em duas casas decimais
// para não vazar ruído de ponto flutuante (ex.: 28.5*1.8 = 51.300000000000004).
func FromCelsius(c float64) Temperature {
	return Temperature{
		Celsius:    round2(c),
		Fahrenheit: round2(CelsiusToFahrenheit(c)),
		Kelvin:     round2(CelsiusToKelvin(c)),
	}
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

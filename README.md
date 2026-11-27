# Clima por CEP — Go + Google Cloud Run

Serviço em Go que recebe um CEP brasileiro, descobre a cidade pelo [ViaCEP](https://viacep.com.br) e devolve a temperatura atual pela [WeatherAPI](https://www.weatherapi.com) em Celsius, Fahrenheit e Kelvin.

## 🌐 URL no Cloud Run

**https://clima-cep-cloudrun-git-378490151653.europe-west1.run.app**

Exemplos de uso:

```bash
# 200 OK — CEP válido
curl https://clima-cep-cloudrun-git-378490151653.europe-west1.run.app/weather/01001000

# 422 Unprocessable Entity — invalid zipcode
curl -i https://clima-cep-cloudrun-git-378490151653.europe-west1.run.app/weather/123

# 404 Not Found — can not find zipcode
curl -i https://clima-cep-cloudrun-git-378490151653.europe-west1.run.app/weather/99999999
```

## API

| Método | Rota | Descrição |
|---|---|---|
| `GET` | `/weather/{cep}` | Rota principal |
| `GET` | `/weather?cep={cep}` | Mesma consulta via query string |
| `GET` | `/?cep={cep}` | Atalho na raiz |
| `GET` | `/healthz` | Health check |

### Respostas

| Cenário | Status | Corpo |
|---|---|---|
| Sucesso | `200` | `{"temp_C":28.5,"temp_F":83.3,"temp_K":301.5}` |
| CEP sem 8 dígitos ou com caracteres inválidos (inclusive hífen) | `422` | `invalid zipcode` |
| CEP com formato válido, mas inexistente | `404` | `can not find zipcode` |
| Falha nas APIs externas | `500` | `internal server error` |

### Conversões

- Fahrenheit: `F = C × 1.8 + 32`
- Kelvin: `K = C + 273` (fórmula do enunciado)

Os valores são arredondados em duas casas decimais para eliminar ruído de ponto flutuante.

> O exemplo de resposta do enunciado (`28.5 → 301.65`) usa `273.15`, mas a fórmula especificada é `C + 273`; o serviço segue a fórmula. A constante fica em [`internal/temperature/temperature.go`](internal/temperature/temperature.go).

## Rodando localmente com Docker

Pré-requisito: uma chave gratuita da WeatherAPI ([cadastro](https://www.weatherapi.com/signup.aspx)).

```bash
cp .env.example .env          # edite e coloque sua WEATHER_API_KEY
docker compose up --build app
```

```bash
curl http://localhost:8080/weather/01001000   # 200
curl http://localhost:8080/weather/123        # 422 invalid zipcode
curl http://localhost:8080/weather/99999999   # 404 can not find zipcode
```

Sem Docker Compose:

```bash
docker build -t clima-cep .
docker run --rm -p 8080:8080 -e WEATHER_API_KEY=sua-chave clima-cep
```

## Testes

Via Docker (não precisa de Go instalado):

```bash
docker compose run --rm --build test
```

ou

```bash
docker build --target test -t clima-cep-test . && docker run --rm clima-cep-test
```

Com Go 1.23+ instalado:

```bash
go test ./... -v
```

Os testes unitários não acessam a internet: os clientes do ViaCEP e da WeatherAPI são testados contra servidores `httptest`, e o handler HTTP é testado com dublês. Eles cobrem as conversões, a validação de CEP, os três cenários do contrato (200/422/404), falhas das APIs externas e a garantia de que a chave da WeatherAPI não vaza em mensagens de erro.

Há também um teste de integração contra as APIs reais:

```bash
WEATHER_API_KEY=sua-chave go test -tags=integration ./internal/handler -run Integration -v
```

## Configuração

| Variável | Obrigatória | Padrão | Descrição |
|---|---|---|---|
| `WEATHER_API_KEY` | sim | — | Chave da WeatherAPI |
| `PORT` | não | `8080` | Porta HTTP (o Cloud Run injeta automaticamente) |
| `VIACEP_BASE_URL` | não | `https://viacep.com.br` | Útil para testes |
| `WEATHERAPI_BASE_URL` | não | `https://api.weatherapi.com` | Útil para testes |

## Estrutura

```
cmd/server/            ponto de entrada: configuração, servidor HTTP e graceful shutdown
internal/cep/          validação de CEP e cliente do ViaCEP
internal/weather/      cliente da WeatherAPI
internal/temperature/  conversões Celsius → Fahrenheit/Kelvin
internal/handler/      rotas HTTP e orquestração
```

A cidade é consultada na WeatherAPI como `Cidade, Estado, Brazil`; se não houver correspondência, o serviço tenta `Cidade, UF, Brazil` e depois `Cidade, Brazil`, sempre ancorado no Brasil para não cair numa cidade homônima de outro país.

## Deploy no Cloud Run

```bash
gcloud run deploy clima-cep \
  --source . \
  --region us-east1 \
  --allow-unauthenticated \
  --set-env-vars WEATHER_API_KEY=sua-chave
```

O `--source .` usa o `Dockerfile` do repositório via Cloud Build. A imagem final é `distroless/static` (≈8 MB), roda como usuário não-root e encerra de forma limpa no `SIGTERM` do Cloud Run.

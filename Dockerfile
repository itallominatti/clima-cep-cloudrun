# syntax=docker/dockerfile:1

FROM golang:1.23-alpine AS base
WORKDIR /app
COPY go.mod go.sum* ./
RUN go mod download
COPY . .

# Estágio de testes: docker build --target test -t clima-cep-test . && docker run --rm clima-cep-test
FROM base AS test
ENV CGO_ENABLED=0
CMD ["go", "test", "./...", "-v", "-count=1"]

FROM base AS build
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

# Imagem final: binário estático + certificados CA, sem shell, usuário não-root.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/server /server
ENV PORT=8080
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/server"]

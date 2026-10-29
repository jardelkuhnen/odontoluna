# Imagem de produção/teste da API (docs/deploy-teste.md).
# Contexto de build: api/ (docker build api; o render.yaml aponta para ela).

FROM golang:1.27 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api

# distroless/static traz CA certs (TLS do Supabase e do SMTP) e tzdata
# (America/Sao_Paulo), roda sem shell e com usuário não-root.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/api /api
USER nonroot:nonroot
# O Render injeta PORT; sem ele a API escuta em :8080.
EXPOSE 8080
ENTRYPOINT ["/api"]

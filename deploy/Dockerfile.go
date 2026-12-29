# syntax=docker/dockerfile:1
FROM golang:1.24-alpine AS builder
WORKDIR /src

COPY backends/go/go.mod backends/go/go.sum ./backends/go/
WORKDIR /src/backends/go
RUN go mod download

COPY backends/go/ ./
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app

COPY --from=builder /out/server /app/server
COPY backends/go/config.yaml /app/config.yaml
COPY db/migrations /app/migrations

ENV APP_DATABASE_MIGRATIONS_DIR=/app/migrations
EXPOSE 8080
ENTRYPOINT ["/app/server"]
CMD ["serve"]

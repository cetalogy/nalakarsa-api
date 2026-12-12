FROM golang:1.25-alpine AS builder

RUN apk add --no-cache git ca-certificates tzdata

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

ARG SERVICE=legacy
RUN --mount=type=cache,target=/root/.cache/go-build \
    case "$SERVICE" in \
      legacy) package="./internal/legacy" ;; \
      identity|community|timeline|gateway) package="./$SERVICE" ;; \
      *) echo "Unknown service: $SERVICE" >&2; exit 1 ;; \
    esac && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /app/service "$package"

FROM alpine:latest

RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -S appgroup \
    && adduser -S appuser -G appgroup

WORKDIR /app

COPY --from=builder /app/service /app/service

USER appuser

EXPOSE 8080

ENTRYPOINT ["/app/service"]

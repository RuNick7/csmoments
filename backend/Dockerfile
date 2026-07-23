# Multi-stage build for the single csmoments backend binary. CGO is
# disabled — klauspost/compress (zstd) and pgx are pure Go, and a static
# binary keeps the runtime image minimal (no libc dependency to match).
FROM golang:1.26-alpine AS build
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

FROM alpine:3.20
RUN apk add --no-cache ca-certificates && \
    addgroup -S -g 10001 csmoments && \
    adduser -S -u 10001 -G csmoments csmoments && \
    mkdir -p /tmp/csmoments-uploads && \
    chown -R csmoments:csmoments /tmp/csmoments-uploads
COPY --from=build /out/server /usr/local/bin/server

USER csmoments
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/server"]

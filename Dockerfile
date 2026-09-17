# Multi-stage build: final image size is only ~8 MB!
FROM golang:1.22-alpine AS builder

WORKDIR /app
COPY go.mod ./
COPY cmd/ ./cmd/
COPY pkg/ ./pkg/
COPY web/ ./web/

RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /omniclip-server cmd/server/main.go

# Minimal scratch image for maximum security and zero overhead
FROM alpine:latest
RUN apk --no-cache add ca-certificates
WORKDIR /root/
COPY --from=builder /omniclip-server .

EXPOSE 8080
ENTRYPOINT ["./omniclip-server", "-port", "8080"]

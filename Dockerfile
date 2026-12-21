FROM golang:1.25-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/mingwenfly ./cmd/server

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata && adduser -D -H app
WORKDIR /app
COPY --from=builder /out/mingwenfly /usr/local/bin/mingwenfly
COPY web /app/web
USER app
ENV PORT=8080 DB_DRIVER=sqlite DB_DSN=/data/mingwenfly.db STATIC_DIR=/app/web UPLOAD_DIR=/data/uploads
VOLUME ["/data"]
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/mingwenfly"]

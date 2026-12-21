FROM node:22-alpine AS web
WORKDIR /web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM golang:1.25-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/mingwenfly ./cmd/server

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata && adduser -D -H app \
    && mkdir -p /data/uploads && chown -R app:app /data
WORKDIR /app
COPY --from=builder /out/mingwenfly /usr/local/bin/mingwenfly
COPY --from=web /web/dist /app/web/dist
USER app
ENV PORT=8080 DB_DRIVER=sqlite DB_DSN=/data/mingwenfly.db STATIC_DIR=/app/web/dist UPLOAD_DIR=/data/uploads
VOLUME ["/data"]
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/mingwenfly"]

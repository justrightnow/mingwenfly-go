.PHONY: build test run tidy docker docker-up docker-down backup restore web web-dev

build: web
	go build -o bin/mingwenfly ./cmd/server

web:
	cd web && npm ci && npm run build

web-dev:
	cd web && npm run dev

test:
	go test ./...

run:
	go run ./cmd/server

tidy:
	go mod tidy

docker:
	docker build -t mingwenfly-go .

docker-up:
	docker compose up -d

docker-down:
	docker compose down

backup:
	mkdir -p backups
	sqlite3 data/mingwenfly.db ".backup backups/mingwenfly-$$(date +%Y%m%d-%H%M%S).db"

restore:
	@test -n "$(FILE)" || (echo "usage: make restore FILE=backups/xxx.db" && exit 1)
	cp "$(FILE)" data/mingwenfly.db

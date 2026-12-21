.PHONY: build test run tidy

build:
	go build -o bin/mingwenfly ./cmd/server

test:
	go test ./...

run:
	go run ./cmd/server

tidy:
	go mod tidy

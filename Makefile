.PHONY: run build test lint up down

run:
	go run ./cmd/weather-api

build:
	go build -o bin/weather-api ./cmd/weather-api

test:
	go test -race -coverpkg=./internal/... ./tests/...

lint:
	@test -z "$$(gofmt -l .)" || { echo "Run gofmt on:"; gofmt -l .; exit 1; }
	go vet ./...

up:
	docker compose up --build

down:
	docker compose down

APP_NAME=room-booking-service
COMPOSE=docker compose
GO_ENV=GOCACHE=$(CURDIR)/.gocache GOMODCACHE=$(CURDIR)/.gomodcache GOPATH=$(CURDIR)/.gopath GOPROXY=https://goproxy.cn,direct GOSUMDB=off

.PHONY: up down logs seed test coverage migrate build run tidy load-test

up:
	$(COMPOSE) up --build

down:
	$(COMPOSE) down -v

logs:
	$(COMPOSE) logs -f app

seed:
	$(COMPOSE) run --rm seed

test:
	$(GO_ENV) go test ./...

coverage:
	$(GO_ENV) go clean -testcache
	$(GO_ENV) go test -count=1 ./... -coverprofile=coverage.out
	$(GO_ENV) go tool cover -func=coverage.out

build:
	$(GO_ENV) go build -buildvcs=false ./cmd/app

run:
	$(GO_ENV) go run -buildvcs=false ./cmd/app

load-test:
	$(GO_ENV) go run -buildvcs=false ./cmd/loadtest --base-url=http://127.0.0.1:8080 --duration=15s --concurrency=20

migrate:
	$(COMPOSE) run --rm migrate

tidy:
	$(GO_ENV) go mod tidy

swagger:
	$(GO_ENV) go run github.com/swaggo/swag/cmd/swag@v1.16.4 init -g cmd/app/main.go -o internal/http/docs

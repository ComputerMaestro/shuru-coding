-include .env
export

BIN := bin/api

.PHONY: help infra-up infra-down infra-logs infra-ps db-seed run build test test-integration vet tidy generate docker-up docker-down

help: ## Show available targets
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-12s %s\n", $$1, $$2}'

## --- Infrastructure ---
infra-up: ## Start Postgres (docker compose) and wait until healthy
	docker compose up -d --wait postgres

infra-down: ## Stop infrastructure containers
	docker compose down

db-seed: ## Insert demo users (run after the API has applied migrations)
	docker compose exec -T postgres psql -U $(DB_USER) -d $(DB_NAME) < scripts/seed_users.sql

## --- Service ---
run: ## Run the API locally
	go run ./cmd/api

build: ## Build the API binary into bin/
	go build -o $(BIN) ./cmd/api

test: ## Run tests
	go test ./... -count=1

TEST_DB_NAME := $(DB_NAME)_test

test-integration: ## Run Postgres integration tests against a separate $(DB_NAME)_test database
	-docker compose exec -T postgres psql -U $(DB_USER) -d $(DB_NAME) -c "CREATE DATABASE $(TEST_DB_NAME)"
	TEST_DATABASE_DSN="host=$(DB_HOST) port=$(DB_PORT) user=$(DB_USER) password=$(DB_PASSWORD) dbname=$(TEST_DB_NAME) sslmode=$(DB_SSLMODE)" \
		go test ./internal/infrastructure/... -count=1 -v

vet: ## Run go vet
	go vet ./...

tidy: ## Tidy go modules
	go mod tidy

generate: ## Regenerate mocks (mockgen)
	go generate ./...

## --- Full stack in docker ---
docker-up: ## Build and run Postgres + API in docker
	docker compose --profile app up -d --build --wait

docker-down: ## Stop full docker stack
	docker compose --profile app down

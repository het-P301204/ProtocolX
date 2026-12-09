# ProtocolX developer tasks. `make help` lists them.
SHELL := /bin/bash

.PHONY: help env build test vet frontend-check check run-api run-web testserver core lab demo down clean

help: ## list targets
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN{FS=":.*?## "}{printf "  %-15s %s\n",$$1,$$2}'

env: ## create .env with a random lab token and DB password (keeps an existing .env)
	@if [ -f .env ]; then echo ".env exists; leaving it alone"; else \
	  sed "s/^PX_LAB_TOKEN=.*/PX_LAB_TOKEN=$$(openssl rand -hex 24)/;s/^POSTGRES_PASSWORD=.*/POSTGRES_PASSWORD=$$(openssl rand -hex 16)/" .env.example > .env && echo "wrote .env"; fi

build: ## build all Go binaries into backend/bin
	cd backend && CGO_ENABLED=0 go build -trimpath -o bin/ ./cmd/...

test: ## Go tests
	cd backend && go test ./...

vet: ## go vet (host OS and Linux)
	cd backend && go vet ./... && GOOS=linux go vet ./...

frontend-check: ## lint, typecheck, unit tests and production build of the UI
	cd frontend && npm ci && npm run lint && npm run typecheck && npm test && npm run build

check: vet test frontend-check ## everything CI runs except container builds

run-api: ## run the API locally (Core profile, in-memory store) on :8080
	cd backend && PX_PROFILE=core PX_CERT_DIR=../.data/certs PX_SAMPLES_DIR=../samples go run ./cmd/protocolx-api

run-web: ## run the UI dev server on :3000 (proxies /api to :8080)
	cd frontend && npm run dev

testserver: build ## run the h1/h2/h3 test server on 127.0.0.1:8443 (lab CA in .data/certs)
	backend/bin/protocolx-testserver --addr 127.0.0.1:8443 --cert-dir .data/certs

core: ## docker compose: Core profile
	docker compose --profile core up -d --build

lab: ## docker compose: Full Lab profile (Linux host or VM)
	docker compose --profile lab up -d --build

demo: ## docker compose: Restricted Demo profile
	docker compose --profile demo up -d --build

down: ## stop every profile
	docker compose --profile core --profile lab --profile demo down

clean: ## remove build output and local data
	rm -rf backend/bin .data frontend/.next

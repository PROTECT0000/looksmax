# Note: if your shell exports a stale GOROOT, the targets below unset it.
GO := env -u GOROOT go

.PHONY: up down migrate seed dev api web test check build embed-model

up:            ## start infrastructure
	docker compose up -d

down:
	docker compose down

embed-model:   ## pull the default embedding model into the Ollama container
	docker compose exec ollama ollama pull bge-m3

migrate:
	cd backend && $(GO) run ./cmd/api migrate

seed:
	cd backend && $(GO) run ./cmd/seed

api:
	cd backend && set -a && [ -f ../.env ] && . ../.env; set +a; $(GO) run ./cmd/api

web:
	cd frontend && npm run dev

dev:
	$(MAKE) -j2 api web

test:
	cd backend && $(GO) test ./...

check:
	cd backend && $(GO) vet ./... && $(GO) test ./...
	cd frontend && npm run check

build:
	cd frontend && npm run build
	rm -rf backend/internal/web/dist && mkdir -p backend/internal/web/dist && cp -R frontend/build/. backend/internal/web/dist/
	cd backend && $(GO) build -o ../bin/looksmax ./cmd/api

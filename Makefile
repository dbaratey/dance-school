.PHONY: up build test smoke dev
up:
	docker compose up --build -d

build:
	mkdir -p .local
	cd web && npm ci && npm run build
	go build -o .local/takt ./cmd/app
	go build -o .local/crm ./cmd/mockcrm

test:
	go vet ./...
	go test -cover -count=1 ./...

smoke:
	mkdir -p .local
	cd web && node tests/smoke.mjs

dev:
	./scripts/local.sh

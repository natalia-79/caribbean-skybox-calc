# LandedTT developer workflow.
# Uses `docker compose` when the Compose plugin is installed and falls back to
# the standalone `docker-compose` binary otherwise.

COMPOSE ?= $(shell docker compose version >/dev/null 2>&1 && echo "docker compose" || echo "docker-compose")
GO_DIR  := services/rate-engine
RUST_DIR := services/tariff-matcher
FX_DIR   := services/fx-audit
FREIGHT_DIR := services/freight-quotes
GATEWAY_DIR := services/landed-quote-gateway
COMPLIANCE_DIR := services/import-compliance
SAVED_DIR := services/saved-quotes
GRADLE ?= gradle
DOTNET  ?= dotnet
PY      ?= python3
KUSTOMIZE ?= $(shell command -v kustomize >/dev/null 2>&1 && echo kustomize || echo "kubectl kustomize")

.PHONY: install dev test lint typecheck validate-data validate-tariffs build preview format \
        go-test go-vet go-build go-run rust-test rust-build rust-run fx-test fx-run freight-test freight-run gateway-test gateway-run compliance-test compliance-run saved-test saved-run saved-migrate py-test db-check \
        docker docker-build docker-up docker-down docker-logs \
        k8s-validate k8s-build k8s-apply-staging k8s-apply-production ci

install:
	npm ci

# Runs the Vite dev server and the Go rate engine together.
dev:
	./scripts/dev.sh

test: go-test rust-test fx-test freight-test gateway-test compliance-test saved-test py-test
	npm test

lint: go-vet
	npm run lint

typecheck:
	npm run typecheck

validate-data:
	$(PY) scripts/validate_data.py

validate-tariffs:
	$(PY) tools/tariff-validator/validate_tariffs.py --benchmark

build:
	npm run build

preview:
	npm run preview

format:
	npm run format
	cd $(GO_DIR) && gofmt -w .

go-test:
	cd $(GO_DIR) && go test -race -cover ./...

go-vet:
	cd $(GO_DIR) && test -z "$$(gofmt -l .)" && go vet ./...

go-build:
	cd $(GO_DIR) && CGO_ENABLED=0 go build -trimpath -o ../../bin/rate-engine ./cmd/server

go-run:
	cd $(GO_DIR) && go run ./cmd/server

rust-test:
	cd $(RUST_DIR) && cargo test --locked

rust-build:
	cd $(RUST_DIR) && cargo build --release --locked

rust-run:
	./scripts/tariff-matcher.sh serve

fx-test:
	cd $(FX_DIR) && $(PY) -m unittest discover -s tests -v

fx-run:
	./scripts/fx-audit.sh serve

freight-test:
	cd $(FREIGHT_DIR) && $(DOTNET) test --nologo

freight-run:
	./scripts/freight-quotes.sh serve

gateway-test:
	cd $(GATEWAY_DIR) && $(GRADLE) --no-daemon test

gateway-run:
	./scripts/landed-quote-gateway.sh serve

compliance-test:
	cd $(COMPLIANCE_DIR) && go vet ./... && go test -race -cover ./...

compliance-run:
	./scripts/import-compliance.sh serve

saved-test:
	bash ./scripts/saved-quotes.sh test

saved-run:
	bash ./scripts/saved-quotes.sh serve

saved-migrate:
	bash ./scripts/saved-quotes.sh migrate

py-test:
	cd tools/tariff-validator && $(PY) -m pytest -q

# Loads db/schema.sql and db/seed.sql twice to confirm the seed is idempotent.
db-check:
	psql "${DATABASE_URL:?set DATABASE_URL}" -v ON_ERROR_STOP=1 -f db/schema.sql -f db/seed.sql -f db/tariff_classification.sql -f db/fx_audit.sql -f db/freight_quotes.sql -f db/import_compliance.sql -f db/seed.sql -f db/tariff_classification.sql -f db/fx_audit.sql -f db/freight_quotes.sql -f db/import_compliance.sql

docker-build:
	docker build -t landedtt-web:local -f Dockerfile .
	docker build -t landedtt-rate-engine:local -f $(GO_DIR)/Dockerfile .
	docker build -t landedtt-tariff-matcher:local -f $(RUST_DIR)/Dockerfile .
	docker build -t landedtt-fx-audit:local -f $(FX_DIR)/Dockerfile .
	docker build -t landedtt-freight-quotes:local -f $(FREIGHT_DIR)/Dockerfile .
	docker build -t landedtt-landed-quote-gateway:local -f $(GATEWAY_DIR)/Dockerfile .
	docker build -t landedtt-import-compliance:local -f $(COMPLIANCE_DIR)/Dockerfile .
	docker build -t landedtt-saved-quotes:local -f $(SAVED_DIR)/Dockerfile .

docker: docker-build

docker-up:
	$(COMPOSE) up --build -d

docker-down:
	$(COMPOSE) --profile monitoring down

docker-logs:
	$(COMPOSE) logs -f

k8s-build:
	$(KUSTOMIZE) build deploy/k8s/base
	$(KUSTOMIZE) build deploy/k8s/overlays/staging
	$(KUSTOMIZE) build deploy/k8s/overlays/production

k8s-validate: k8s-build
	@for o in base overlays/staging overlays/production; do \
		echo "validating deploy/k8s/$$o"; \
		$(KUSTOMIZE) build deploy/k8s/$$o | kubeconform -strict -summary -kubernetes-version 1.31.0; \
	done

k8s-apply-staging:
	kubectl apply -k deploy/k8s/overlays/staging

k8s-apply-production:
	kubectl apply -k deploy/k8s/overlays/production

ci: typecheck lint test validate-data validate-tariffs build

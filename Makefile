.PHONY: install dev test lint typecheck validate-data build preview format docker docker-up ci

install:
	npm ci

dev:
	npm run dev

test:
	npm test

lint:
	npm run lint

typecheck:
	npm run typecheck

validate-data:
	python3 scripts/validate_data.py

build:
	npm run build

preview:
	npm run preview

format:
	npm run format

docker:
	docker build -t landedtt:local .

docker-up:
	docker compose up --build

ci: typecheck lint test validate-data build

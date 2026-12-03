GO ?= go
GOBIN ?= $(HOME)/go/bin
BIN ?= bin

.PHONY: all build test test-integration run up down migrate sqlc sqlc-vet sqllint explaingate oapi lint check token

all: check

build:
	$(GO) build ./...

test:
	$(GO) test -race ./...

test-integration:
	$(GO) test -race -tags=integration ./...

run:
	$(GO) run ./cmd/api

up:
	docker compose up -d postgres

down:
	docker compose down

migrate:
	$(GO) run ./cmd/migrate up

sqlc:
	$(GOBIN)/sqlc generate

sqlc-vet:
	SQLC_VET_DB_URI="$${SQLC_VET_DB_URI:?set SQLC_VET_DB_URI}" $(GOBIN)/sqlc vet -f sqlc.vet.yaml

sqllint:
	CGO_ENABLED=0 $(GO) run ./cmd/sqllint

explaingate:
	TEST_DATABASE_URL="$${TEST_DATABASE_URL:?set TEST_DATABASE_URL}" $(GO) run ./cmd/explaingate

oapi:
	$(GOBIN)/oapi-codegen -config api/oapi-codegen.yaml api/openapi/orders.yaml

lint:
	golangci-lint run ./...

check: lint test

token:
	$(GO) run ./cmd/devtoken

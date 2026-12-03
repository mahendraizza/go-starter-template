GO ?= go
GOBIN ?= $(HOME)/go/bin
BIN ?= bin

BENCH_COUNT ?= 6
BENCH_ALLOW_NEW ?= 0
BENCH_BASE_REF ?= $(shell git merge-base HEAD main 2>/dev/null || echo main)
BENCH_DIR ?= .bench
BENCH_PKGS ?= ./internal/modules/orders/usecase

.PHONY: all build test test-integration run up down migrate sqlc sqlc-vet sqllint explaingate bench oapi lint check token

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

bench:
	@git worktree remove --force $(BENCH_DIR)/base >/dev/null 2>&1 || true
	rm -rf $(BENCH_DIR)
	git worktree prune
	mkdir -p $(BENCH_DIR)
	git worktree add --detach $(BENCH_DIR)/base $(BENCH_BASE_REF)
	@# Enam invokes interleaved -count=1 ekuivalen dengan -count=6, tanpa noise urutan.
	@for i in $$(seq 1 $(BENCH_COUNT)); do \
		(cd $(BENCH_DIR)/base && $(GO) test -run '^$$' -bench . -benchmem -count=1 $(BENCH_PKGS)) >> $(BENCH_DIR)/base.txt || exit 1; \
		$(GO) test -run '^$$' -bench . -benchmem -count=1 $(BENCH_PKGS) >> $(BENCH_DIR)/head.txt || exit 1; \
	done
	git worktree remove --force $(BENCH_DIR)/base
	$(GO) run ./cmd/benchgate $(if $(filter 1,$(BENCH_ALLOW_NEW)),-allow-new-benchmarks) -base $(BENCH_DIR)/base.txt -head $(BENCH_DIR)/head.txt

oapi:
	$(GOBIN)/oapi-codegen -config api/oapi-codegen.yaml api/openapi/orders.yaml

lint:
	golangci-lint run ./...

check: lint test

token:
	$(GO) run ./cmd/devtoken

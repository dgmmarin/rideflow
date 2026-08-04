# RideFlow — developer convenience targets.
# All production operations go through docker compose.

.PHONY: up down logs test lint build help

## up: Start the full platform
up:
	docker compose -f docker/docker-compose.yml up --build

## up-infra: Start infra only (postgres, redis, nats)
up-infra:
	docker compose -f docker/docker-compose.yml up postgres redis nats

## down: Stop all containers, keep volumes
down:
	docker compose -f docker/docker-compose.yml down

## down-v: Stop all containers and delete volumes
down-v:
	docker compose -f docker/docker-compose.yml down -v

## logs: Tail logs for a service. Usage: make logs SVC=auth
logs:
	docker compose -f docker/docker-compose.yml logs -f $(SVC)

## test: Run all Go tests (requires Go installed locally or use test-docker)
test:
	go test ./services/.../... -race -count=1

## test-docker: Run tests in a Go container (no local Go needed)
test-docker:
	docker run --rm \
	  -v $(PWD):/src -w /src \
	  -e GOFLAGS="-mod=mod" \
	  golang:1.22-alpine \
	  go test ./services/.../... -race -count=1

## build: Build all service images
build:
	docker compose -f docker/docker-compose.yml build

## sync: Sync go.work modules (generates go.sum files). Requires Go.
sync:
	go work sync

## smoke: Probe the gateway after stack is up
smoke:
	curl -fsS http://localhost:8080/healthz && echo " /healthz OK"
	curl -fsS http://localhost:8080/readyz  && echo " /readyz OK"

help:
	@grep -E '^##' Makefile | sed 's/## //'

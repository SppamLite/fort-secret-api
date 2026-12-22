.DEFAULT_GOAL := help

ENGINE ?= podman
IMAGE ?= localhost/fort-secret-api:test
PORT ?= 8080
BUILD_FLAGS ?=
RUN_FLAGS = --env-file .env.example -e HTTP_HOST=0.0.0.0 \
	--read-only --cap-drop ALL --security-opt no-new-privileges

.PHONY: help test run image container smoke

help: ## List available commands
	@awk -F ':.*## ' '/^[a-z-]+:.*## / {printf "  make %-12s %s\n", $$1, $$2}' Makefile
	@printf '\nPush a branch to test the image. The default branch publishes :latest.\nPush a version tag (e.g. v0.1.0) to publish a release and compose.yaml.\n'

test: ## Run Go tests and vet
	go test ./...
	go vet ./...

run: ## Run from source with the trusted .env file (defaults to .env.example)
	@set -a; if test -f .env; then . ./.env; else . ./.env.example; fi; set +a; exec go run .

image: ## Build the Linux amd64 image locally
	$(ENGINE) build --platform linux/amd64 $(BUILD_FLAGS) -f Containerfile -t "$(IMAGE)" .

container: image ## Build and run with .env.example on localhost (PORT=8080)
	$(ENGINE) run --rm $(RUN_FLAGS) -p 127.0.0.1:$(PORT):8080 "$(IMAGE)"

smoke: image ## Build, test both endpoints on a temporary port, then remove the container
	@set -eu; \
	cid=$$($(ENGINE) run -d $(RUN_FLAGS) -p 127.0.0.1::8080 "$(IMAGE)"); \
	trap '$(ENGINE) rm -f "$$cid" >/dev/null' EXIT; \
	base=http://$$($(ENGINE) port "$$cid" 8080/tcp); \
	curl -fsS --retry 5 --retry-connrefused "$$base/healthz" | jq -e '.status == "ok"'; \
	test "$$(curl -sS -o /dev/null -w '%{http_code}' "$$base/api/env-variables")" = 401; \
	curl -fsS -H 'Authorization: Bearer local-demo-only' "$$base/api/env-variables" | \
		jq -e '.APP_ENV == "development" and .API_TOKEN_SOURCE == "environment" and (has("API_TOKEN") | not)'; \
	echo 'Both endpoints passed.'

VERSION ?= $(shell cat VERSION)
GIT_COMMIT := $(shell git rev-parse HEAD 2>/dev/null)
GIT_COMMIT_SHORT := $(shell git rev-parse --short=12 HEAD 2>/dev/null)
GIT_EXACT_TAG := $(shell git describe --exact-match --match 'v$(VERSION)' --tags 2>/dev/null)
RELEASE_BUILD := 0
BUILD_VERSION := $(VERSION)
ifneq ($(GIT_EXACT_TAG),v$(VERSION))
  ifneq ($(GIT_COMMIT_SHORT),)
    BUILD_VERSION := $(VERSION)-dev+$(GIT_COMMIT_SHORT)
  endif
else
  RELEASE_BUILD := 1
endif
GIT_DIRTY := $(shell git status --porcelain --untracked-files=no 2>/dev/null)
BUILD_DIRTY := false
ifneq ($(GIT_DIRTY),)
  BUILD_DIRTY := true
endif
BUILD_TIME := $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
ifneq ($(SOURCE_DATE_EPOCH),)
  BUILD_TIME := $(shell date -u -d @$(SOURCE_DATE_EPOCH) +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || date -u -r $(SOURCE_DATE_EPOCH) +%Y-%m-%dT%H:%M:%SZ)
endif
LDFLAGS  = -s -w -X main.version=$(BUILD_VERSION) -X main.commit=$(GIT_COMMIT) -X main.releaseBuild=$(RELEASE_BUILD) -X main.buildTime=$(BUILD_TIME) -X main.dirty=$(BUILD_DIRTY)
BIN      = core/bin

.PHONY: all web core test test-fast test-web test-docs test-scripts test-platform lint run cross clean check-version package-server

# Go embeds the generated dashboard. Keep this ordered even under make -j.
all: web
	$(MAKE) core

## web: build the Vue dashboard into core/internal/api/ui/dist (embedded by Go)
web: check-version
	cd web && npm ci && npm run build

## core: build monitord for the current platform
core:
	cd core && go build -trimpath -ldflags "$(LDFLAGS)" -o ../$(BIN)/monitord ./cmd/monitord

## run: build web + core and start the agent on :19999
run: all
	$(BIN)/monitord -listen :19999 -data-dir ./data

test:
	python3 scripts/check-release-version.py
	$(MAKE) test-scripts
	cd core && go vet ./... && go test -race -p 1 ./...
	$(MAKE) test-web

## test-fast: focused development checks, without browsers or platform collectors
# Reuses installed npm dependencies and stable embedded UI (no concurrent build).
# Full race coverage remains in make test; this is deliberately a smaller gate.
test-fast: check-version
	$(MAKE) test-scripts
	$(MAKE) test-web
	cd core && go test ./cmd/monitord ./internal/architecture ./internal/api ./internal/registry ./internal/plugins ./internal/trapper

## test-web: pure models, dependency boundaries and TypeScript (no daemon/browser)
test-web:
	cd web && npm run test:unit && npm run check:architecture && npm run typecheck

## test-platform: rebuild and exercise plugin lifecycle, API and browser integration
# Sequential prerequisites prevent stale UI/binaries, including under make -j.
# Requires Go/Node/Python and Chromium (or MONITOR_BROWSER_CHANNEL=chrome).
# Process fixtures require macOS/Linux.
test-platform: all
	$(MAKE) test-web
	cd core && go test -race -p 1 ./internal/plugins ./internal/api ./internal/collect ./internal/config ./cmd/monitord
	python3 scripts/verify-plugin-platform.py
	python3 scripts/auth-fixtures/verify_saml_e2e.py --bin core/bin/monitord
	cd web && npm run test:e2e -- e2e/plugins.spec.ts e2e/plugin-runtime.spec.ts e2e/api-contract.spec.ts e2e/functions.spec.ts

.PHONY: check-storage
check-storage:
	python3 scripts/check-storage.py

## test-scripts: all local build/acceptance-script fixtures, no live services
test-scripts: test-docs check-storage
	python3 scripts/check_storage_test.py
	bash scripts/build-android-server_test.sh
	python3 scripts/check_release_assets_test.py
	python3 scripts/package-server-release_test.py
	python3 scripts/sync-release-version_test.py
	python3 scripts/check_release_version_test.py
	python3 scripts/stamp_app_version_test.py
	python3 scripts/benchmark_runtime_test.py
	python3 scripts/soak_config_test.py
	python3 scripts/sample_resources_test.py
	python3 scripts/verify-zabbix-gap.py
	python3 scripts/verify_zabbix_gap_test.py

## test-docs: local Markdown paths and heading anchors, without network access
test-docs:
	python3 scripts/check_doc_links_test.py
	python3 scripts/check-doc-links.py

lint:
	cd core && test -z "$$(gofmt -l .)" && go vet ./...

check-version:
	# Source versions must agree; a forward bump can precede release.yml's tag.
	python3 scripts/check-release-version.py

# Rebuild embedded UI before cross-compilation, including under make -j.
package-server: web
	python3 scripts/package-server-release.py --build

## cross: build server binaries for all supported server platforms
cross:
	cd core && \
	GOOS=linux   GOARCH=amd64 go build -trimpath -ldflags "$(LDFLAGS)" -o ../$(BIN)/monitord-linux-amd64   ./cmd/monitord && \
	GOOS=linux   GOARCH=arm64 go build -trimpath -ldflags "$(LDFLAGS)" -o ../$(BIN)/monitord-linux-arm64   ./cmd/monitord && \
	GOOS=darwin  GOARCH=amd64 go build -trimpath -ldflags "$(LDFLAGS)" -o ../$(BIN)/monitord-darwin-amd64  ./cmd/monitord && \
	GOOS=darwin  GOARCH=arm64 go build -trimpath -ldflags "$(LDFLAGS)" -o ../$(BIN)/monitord-darwin-arm64  ./cmd/monitord && \
	GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "$(LDFLAGS)" -o ../$(BIN)/monitord-windows-amd64.exe ./cmd/monitord && \
	GOOS=freebsd GOARCH=amd64 go build -trimpath -ldflags "$(LDFLAGS)" -o ../$(BIN)/monitord-freebsd-amd64 ./cmd/monitord && \
	GOOS=freebsd GOARCH=arm64 go build -trimpath -ldflags "$(LDFLAGS)" -o ../$(BIN)/monitord-freebsd-arm64 ./cmd/monitord && \
	GOOS=android GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o ../$(BIN)/monitord-android-arm64 ./cmd/monitord

clean:
	rm -rf $(BIN) core/internal/api/ui/dist/assets core/internal/api/ui/dist/icons core/internal/api/ui/dist/licenses \
		core/internal/api/ui/dist/index.html core/internal/api/ui/dist/favicon.svg core/internal/api/ui/dist/manifest.webmanifest

.PHONY: verify-durability bench soak
verify-durability: core
	python3 scripts/verify-durability.py

bench:
	cd core && go test -run '^$$' -bench 'Benchmark(Append2000Series|Query24Hours600Points)' -benchtime=10000x -benchmem ./internal/tsdb
	cd core && go test -run '^$$' -bench BenchmarkCheckpoint2000Series -benchtime=1x -benchmem ./internal/tsdb

soak: core
	python3 scripts/soak.py --seconds 120

.PHONY: acceptance hub-load
hub-load: core
	python3 scripts/load-hub.py

# Install the documented Go/Node/Flutter toolchains and Playwright browser first.
# Keep UI generation before compilation of the embedded server.
acceptance:
	$(MAKE) all
	$(MAKE) test
	bash scripts/smoke.sh
	python3 scripts/verify-packaging-pidfile.py
	python3 scripts/verify-cloud-host.py
	python3 scripts/verify-cloud-host-doc.py
	python3 scripts/verify-default-auth.py
	python3 scripts/verify-plugin-platform.py
	python3 scripts/auth-fixtures/verify_saml_e2e.py --bin core/bin/monitord
	python3 scripts/verify-actions.py
	python3 scripts/verify-ai-analysis.py
	python3 scripts/verify-operations.py
	python3 scripts/verify-service-workflow.py
	python3 scripts/verify-notifications.py
	python3 scripts/verify-notification-services.py
	python3 scripts/verify-push-services.py
	python3 scripts/verify-maintenance.py
	python3 scripts/verify-alert-rules.py
	python3 scripts/verify-durability.py
	@if [ "$$(uname -s)" = "Darwin" ]; then \
		python3 scripts/verify-apps-identity.py --require-clean-startup; \
	fi
	python3 scripts/verify-device-monitoring.py
	python3 scripts/verify-agent-hub.py
	python3 scripts/verify-agent-hub.py --protocol mqtt
	python3 scripts/load-hub.py
	python3 scripts/soak.py --seconds $${MONITOR_SOAK_SECONDS:-120}
	cd web && npm run test:e2e
	cd app && flutter analyze && flutter test
	$(MAKE) cross

.PHONY: build test vet eval validate check-boundaries check-trust-store run clean web web-verify web-audit e2e cover

BINARY := bin/agentmem
PKG := ./...
# Coverage profile is a build artifact, not a committed file (see .gitignore).
COVERPROFILE ?= coverage.out

# Build stamping: release builds report "tag@commit", e.g. v1.5.0@cd9a8b9.
# VERSION is the exact tag on HEAD only: a commit that is not a release tag
# builds as dev, so a local build never claims a release it did not come from.
# COMMIT is the seven character revision; dev/unknown are the last-resort
# fallbacks so an unstamped build never claims a release either.
VERSION ?= $(shell git describe --tags --exact-match 2>/dev/null || echo dev)
COMMIT ?= $(shell git rev-parse HEAD 2>/dev/null | cut -c1-7)
ifeq ($(COMMIT),)
COMMIT := unknown
endif
LDFLAGS := -s -w \
	-X agentmem/internal/config.Version=$(VERSION) \
	-X agentmem/internal/config.Commit=$(COMMIT)

# The console is compiled in: internal/webui/dist is the Vite output and is
# committed, so `go build` and `go test ./...` stay offline and bun-free.
build:
	go build -ldflags="$(LDFLAGS)" -o $(BINARY) ./cmd/agentmem

test:
	go test $(PKG) -count=1

# Per-package statement coverage is a hard gate: every package must be
# exercised by tests inside that package (see docs/testing.md). The script also
# fails when a package has no tests at all, so a new package cannot slip in
# uncovered. Exclusions are supported but currently empty on purpose.
cover:
	go test $(PKG) -count=1 -covermode=atomic -coverprofile=$(COVERPROFILE)
	go run ./scripts/coverage -profile $(COVERPROFILE)

vet:
	go vet $(PKG)

eval:
	go run ./cmd/agentmem eval --dataset testdata/eval.jsonl

validate:
	go run ./cmd/agentmem validate --env .env.example

# SDK boundaries are declared as data in plugin.yaml, never as code comments.
check-boundaries:
	@if grep -RIn --exclude-dir=.git --exclude-dir=bin --exclude-dir=dist --exclude=Makefile -e 'TODO'"(real)" .; then \
		echo "SDK boundary annotations must live in plugin.yaml sdk_boundary"; exit 1; \
	else \
		echo "SDK boundaries are declarative"; \
	fi
	@go test ./internal/plugins/... -count=1

# Offline trust-store gate for the eMudhra/emSign CA key compromise (2026-10).
# Fingerprints are matched locally; online probes produce false positives
# behind forward/intercepting proxies and are deliberately not used.
check-trust-store:
	@./scripts/check-emudhra.sh

run: build
	./$(BINARY) serve --env .env

# Vite writes straight into the embedded package (web/vite.config.js), so a
# rebuild replaces internal/webui/dist in place and `make build` picks it up.
web:
	cd web && bun install --frozen-lockfile && bun run build

# Drift check for a machine that has bun: rebuild and fail if the committed
# embed output differs from what the current sources produce.
web-verify:
	cd web && bun install --frozen-lockfile && bun run build
	@if ! git diff --quiet -- internal/webui/dist; then \
		echo "internal/webui/dist is stale: rebuild and commit it (make web)"; \
		git --no-pager diff --stat -- internal/webui/dist; exit 1; \
	else \
		echo "embedded console matches the sources"; \
	fi

# Source-level rendering/slop check (no browser needed). The CLI version is
# pinned by web/package.json's devDependency, so `bun run audit` resolves the
# lockfile copy instead of drifting with @latest. The element-level findings
# cleared in v13 (tiny functional text, docs line width, bordered scroll
# container, heading outline) are pinned as assertions in
# `web/tests/style.test.mjs` ("element-level rendering invariants") and run
# here too, so a one-line CSS/JS change cannot quietly regress them. The full
# browser pass (live contrast, spacing) still needs a running app + Chrome/Edge:
#   cd web && bun run dev   # then: bun run audit:live
web-audit:
	cd web && bun run audit && bun test tests/style.test.mjs

# User-perspective black-box acceptance: compile the real binary and drive the CLI against a real HTTP server.
# Offline by default (GOPROXY=off), with no Postgres, network or credentials required; temporary artifacts are reclaimed.
# Set E2E_PG_DSN to use a caller-provisioned PostgreSQL database (restore/merge use the _restore/_merge databases).
# Examples: make e2e / make e2e E2E_ARGS='--no-gates' / make e2e E2E_ARGS='--filter ^H --keep'
e2e:
	./scripts/e2e.sh $(E2E_ARGS)

# internal/webui/dist is a committed build input (`//go:embed`), never cleaned:
# removing it would break `go build` for everyone without bun.
clean:
	rm -rf bin
	rm -f $(COVERPROFILE)

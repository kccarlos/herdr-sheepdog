MODULE     := github.com/kccarlos/herdr-sheepdog
BINARY     := sheepdog
CMD        := ./cmd/sheepdog

VERSION    := $(shell git describe --tags --match 'v*' --always --dirty 2>/dev/null || echo dev)
COMMIT     := $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
DATE       := $(shell date -u +%Y-%m-%dT%H:%M:%SZ)

LDFLAGS    := -X 'main.version=$(VERSION)' -X 'main.commit=$(COMMIT)' -X 'main.date=$(DATE)'

.PHONY: build test test-web test-panel sync-layout lint vet cross clean install run-dev changelog eval eval-live release-sign

build:
	go build -ldflags "$(LDFLAGS)" -o bin/$(BINARY) $(CMD)

# Copies the already-built binary to ~/.local/bin/ (expected on PATH).
# Unlinks first: cp over an existing file keeps the inode, and macOS then
# SIGKILLs the new binary because its cached code signature no longer matches.
install: build
	mkdir -p $(HOME)/.local/bin
	rm -f $(HOME)/.local/bin/$(BINARY)
	cp bin/$(BINARY) $(HOME)/.local/bin/$(BINARY)

# A daemon you can poke from /debug without a mic, herdr, or a Gemini key.
run-dev: build
	./bin/$(BINARY) serve --voice=off --herdr=mock --dev

# Signs and notarizes the darwin binary of a published release on this Mac
# and replaces its tarball and checksums.txt (dev/guides/signing.md). Local
# fallback: release.yml's sign-macos job normally does this in Actions.
#   make release-sign TAG=v0.1.0 [DRY_RUN=1]
release-sign:
	@test -n "$(TAG)" || { echo "usage: make release-sign TAG=v0.1.0 [DRY_RUN=1]"; exit 2; }
	./scripts/release-sign.sh $(if $(DRY_RUN),--dry-run) $(TAG)

# Regenerates CHANGELOG.md from changes/*.md (scripts/changelog/changes.py;
# needs the tags: git fetch --tags). The commit list of each release stays in
# its GitHub Release (scripts/changelog.sh). TAG=v0.1.40 or TAG=ios-v0.2.23
# writes it as it will be once that tag is cut (the release prep PR; name
# both, TAG="v0.1.40 ios-v0.2.23", while the other's prep waits for its tag;
# dev/guides/release.md); TAG_DATE=YYYY-MM-DD sets the tag's date (default today).
changelog:
	python3 -I scripts/changelog/changes.py changelog $(foreach t,$(TAG),--as-tag $(t)) $(if $(TAG_DATE),--date $(TAG_DATE)) --out CHANGELOG.md

# internal/factory starts about 128,000 git processes; on a Mac that takes over
# go test's default of 10 minutes (CI's Linux runner: about 4).
test:
	go test -race -timeout=30m ./...

# The herdr-app panel's tests (net/ and model/ of the mod; no herdr imports,
# so plain node runs them).
PANEL_TESTS := mods/sheepdog/*/*.test.mjs

# Browser-side unit tests (web/voice/*.test.mjs, web/debug/*.test.mjs; plain
# node --test, no npm), and the panel's. Skipped when node is not on PATH so
# `make test` stays Go-only.
test-web:
	@if command -v node >/dev/null 2>&1; then \
		node --test 'web/voice/*.test.mjs' 'web/debug/*.test.mjs' 'web/static/*.test.mjs' 'web/setup/*.test.mjs' 'web/factory/*.test.mjs' '$(PANEL_TESTS)'; \
	else \
		echo "test-web: node not found, skipping"; \
	fi

# Only the panel's tests (part of test-web, which CI runs).
test-panel:
	@if command -v node >/dev/null 2>&1; then \
		node --test '$(PANEL_TESTS)'; \
	else \
		echo "test-panel: node not found, skipping"; \
	fi

# Write the gallery's generated mod folders (the layout listing's panel and the
# software factory mod) from mods/sheepdog: scripts/gallery, spec in gallery.go.
# TestGalleryCopiesStayInSync rejects a missing, extra or different file.
sync-layout:
	go run ./scripts/gallery

lint:
	golangci-lint run

# Conversation eval sets (testdata/eval): offline — the assistant cases
# are only validated, every orchestrator case (svp, regressions, extracted,
# expanded) runs through the orchestrator with a scripted fake model
# (internal/eval), and the phrasing checks are listed as skipped. The L0
# gate of dev/archive/iteration-2.md; see dev/reference/roles.md "The L0 eval corpus".
# `eval sim` runs every simulated-user scenario (testdata/eval/sim) on the
# real supervisor with the scripted orchestrator and user: a harness check of the
# scenario files (the live campaign is `eval sim --live`, dev/archive/iteration-2.md).
# `bench validate` checks the voice bench's scenarios and openings manifest
# (testdata/bench, dev/reference/bench.md) without any model.
eval: build
	./bin/$(BINARY) eval --set all
	./bin/$(BINARY) eval sim
	./bin/$(BINARY) bench validate

# Same, but calls the real model (gemini-3.5-flash, plain text, never
# Live audio): needs a Gemini key (GEMINI_API_KEY or --env-file) and
# burns real quota (the free tier's, if that's what's configured) — run
# it sparingly, it never hot-retries on a 429. Only the two small
# hand-written sets: the corpus is hundreds of cases (dev/archive/iteration-2.md
# rule 6: live runs ≤ 30 cases, when the orchestrator says so; use
# --set regressions or --filter for more).
eval-live: build
	./bin/$(BINARY) eval --set assistant --live --env-file .env
	./bin/$(BINARY) eval --set svp --live --env-file .env

vet:
	go vet ./...

cross:
	mkdir -p dist
	CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o dist/$(BINARY)-darwin-arm64 $(CMD)
	CGO_ENABLED=0 GOOS=linux  GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o dist/$(BINARY)-linux-amd64  $(CMD)
	CGO_ENABLED=0 GOOS=linux  GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o dist/$(BINARY)-linux-arm64  $(CMD)

clean:
	rm -rf bin dist

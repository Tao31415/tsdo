GO      ?= go
DIST    ?= dist
VERSION ?= 0.1.0
REPO    ?= Tao31415/tsdo
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
DATE    ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS := -s -w \
	-X tsdo/internal/buildinfo.Version=$(VERSION) \
	-X tsdo/internal/buildinfo.Commit=$(COMMIT) \
	-X tsdo/internal/buildinfo.Date=$(DATE) \
	-X tsdo/internal/buildinfo.Repo=$(REPO)

.PHONY: all build build-lite build-all test vet js-check fmt fmt-check check release-local clean

all: check build

build:
	mkdir -p $(DIST)
	$(GO) build -ldflags "$(LDFLAGS)" -o $(DIST)/tsdo .

build-lite:
	mkdir -p $(DIST)
	$(GO) build -tags lite -ldflags "$(LDFLAGS)" -o $(DIST)/tsdo-lite .

build-all: build build-lite

test:
	$(GO) test ./...

vet:
	$(GO) vet ./...
	$(GO) vet -tags lite ./...

fmt:
	$(GO) fmt ./...

fmt-check:
	@out="$$(gofmt -l .)"; if [ -n "$$out" ]; then echo "unformatted files:"; echo "$$out"; exit 1; fi

js-check:
	@if command -v node >/dev/null 2>&1; then \
		node --check internal/api/web/app.js; \
	else \
		echo "node not found; skipping js-check"; \
	fi

check: fmt-check vet js-check test
	$(GO) build ./...
	$(GO) build -tags lite ./...

# Cross-compile the exact asset names used by GitHub releases.
release-local:
	mkdir -p $(DIST)
	@for spec in "linux-x86_64 linux amd64" "macos-arm64 darwin arm64" "windows-x86_64 windows amd64"; do \
		set -- $$spec; name=$$1; os=$$2; arch=$$3; \
		for variant in full lite; do \
			tags=""; suffix=""; [ "$$variant" = lite ] && tags="-tags lite" && suffix="-lite"; \
			ext=""; [ "$$os" = windows ] && ext=".exe"; \
			out="$(DIST)/tsdo-$$name$$suffix$$ext"; \
			echo "building $$out"; \
			GOOS=$$os GOARCH=$$arch CGO_ENABLED=0 $(GO) build $$tags -ldflags "$(LDFLAGS)" -o $$out . || exit 1; \
		done; \
	done
	@cd $(DIST) && if command -v sha256sum >/dev/null 2>&1; then \
		sha256sum tsdo-* > checksums.txt; \
	else \
		shasum -a 256 tsdo-* > checksums.txt; \
	fi
	@echo "artifacts in $(DIST):" && ls -l $(DIST)

clean:
	rm -rf $(DIST)

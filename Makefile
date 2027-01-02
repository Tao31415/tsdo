GO      ?= go
DIST    ?= dist
VERSION ?= v0.2.0-rc.1
REPO    ?= Tao31415/tsdo
LDFLAGS := -s -w -X tsdo/internal/buildinfo.Repo=$(REPO)

.PHONY: all build test vet js-check fmt fmt-check check release-local verify-local clean

all: check build

build:
	mkdir -p $(DIST)
	$(GO) build -ldflags "$(LDFLAGS)" -o $(DIST)/tsdo .

test:
	$(GO) test ./...

vet:
	$(GO) vet ./...

fmt:
	$(GO) fmt ./...

fmt-check:
	@out="$$(gofmt -l .)"; if [ -n "$$out" ]; then echo "unformatted files:"; echo "$$out"; exit 1; fi

js-check:
	@if command -v node >/dev/null 2>&1; then \
		node --check internal/api/web/app.js && node --check internal/api/web/history.js && node --check internal/api/web/submission.js && node --test internal/api/web/*.test.js; \
	else \
		echo "node not found; skipping js-check"; \
	fi

check: fmt-check vet js-check test
	$(GO) build ./...

# Build once. The evidence file is a sibling, never an attachment.
release-local:
	$(GO) run ./internal/releasecmd -dist "$(DIST)" -tag "$(VERSION)" -repo "$(REPO)"

verify-local:
	$(GO) run ./internal/releasecmd -verify -dist "$(DIST)" -tag "$(VERSION)" -repo "$(REPO)"

clean:
	rm -rf $(DIST)

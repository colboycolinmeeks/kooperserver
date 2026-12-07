# Kooper Server (ks) — development Makefile. Run `make help` for the list of targets.

BINARY   := ks
PKG      := ./cmd/ks
BIN_DIR  := bin
DIST_DIR := dist
DEPLOY_DIR ?= $(HOME)/git/bin

GO       ?= go
# The version lives in internal/version/version.go (const Version); the git
# commit is recorded by Go itself and the build date is stamped here.
VERSION  ?= $(shell sed -n 's/^const Version = "\(.*\)"/\1/p' internal/version/version.go)
BUILD_DATE := $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
VERSION_PKG := $(shell $(GO) list -m)/internal/version
LDFLAGS  := -s -w -X $(VERSION_PKG).BuildDate=$(BUILD_DATE)
GOFLAGS  ?=

# Platforms for `make release`.
PLATFORMS := linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64 freebsd/amd64

# Host executable suffix (.exe on Windows).
EXE := $(shell $(GO) env GOEXE)

# Folder or file `make run` and `make serve` serve.
ARGS ?= .

.DEFAULT_GOAL := build

.PHONY: help
help: ## Show this help
	@awk 'BEGIN {FS = ":.*##"; printf "Usage: make \033[36m<target>\033[0m\n\n"} \
		/^[a-zA-Z_-]+:.*##/ { printf "  \033[36m%-13s\033[0m %s\n", $$1, $$2 }' $(MAKEFILE_LIST)

.PHONY: build
build: ## Build ./bin/ks
	@mkdir -p $(BIN_DIR)
	$(GO) build $(GOFLAGS) -trimpath -ldflags '$(LDFLAGS)' -o $(BIN_DIR)/$(BINARY)$(EXE) $(PKG)

.PHONY: debug
debug: ## Build ./bin/ks with debug symbols and the race detector
	@mkdir -p $(BIN_DIR)
	$(GO) build $(GOFLAGS) -race -gcflags 'all=-N -l' -ldflags '-X $(VERSION_PKG).BuildDate=$(BUILD_DATE)' -o $(BIN_DIR)/$(BINARY)$(EXE) $(PKG)

.PHONY: run
run: build ## Build and run (make run ARGS=~/sites/blog; default: the current folder)
	./$(BIN_DIR)/$(BINARY)$(EXE) $(ARGS)

.PHONY: serve
serve: build ## Build and serve without the UI, logging requests (make serve ARGS=~/sites/blog)
	./$(BIN_DIR)/$(BINARY)$(EXE) -s $(ARGS)

.PHONY: test
test: ## Run the tests
	$(GO) test $(GOFLAGS) ./...

.PHONY: test-race
test-race: ## Run the tests with the race detector
	$(GO) test $(GOFLAGS) -race ./...

.PHONY: cover
cover: ## Run tests with coverage and write coverage.html
	$(GO) test $(GOFLAGS) -coverprofile=coverage.out ./...
	$(GO) tool cover -func=coverage.out | tail -1
	$(GO) tool cover -html=coverage.out -o coverage.html
	@echo "Open coverage.html to browse coverage"

.PHONY: fmt
fmt: ## Format all Go code
	gofmt -s -w .

.PHONY: fmt-check
fmt-check: ## Fail if any Go file needs formatting
	@out=$$(gofmt -s -l .); if [ -n "$$out" ]; then echo "Needs gofmt:"; echo "$$out"; exit 1; fi

.PHONY: vet
vet: ## Run go vet
	$(GO) vet ./...

# staticcheck, pinned so everyone and CI run the same checks. `go run`
# fetches it into the module cache the first time; staticcheck.conf turns
# on the checks that doc comments start with the name they describe.
STATICCHECK ?= honnef.co/go/tools/cmd/staticcheck@v0.8.2

.PHONY: lint
lint: vet ## Run go vet and staticcheck (pinned; see staticcheck.conf)
	$(GO) run $(STATICCHECK) ./...

.PHONY: tidy
tidy: ## Tidy go.mod / go.sum
	$(GO) mod tidy

.PHONY: deps
deps: ## Download module dependencies
	$(GO) mod download

.PHONY: check
check: fmt-check lint test-race ## Everything CI should run: format check, vet, staticcheck, tests with the race detector

.PHONY: install
install: ## Install ks into $GOBIN (or $GOPATH/bin)
	@dir="$$($(GO) env GOBIN)"; [ -n "$$dir" ] || dir="$$($(GO) env GOPATH)/bin"; \
	mkdir -p "$$dir" && \
	$(GO) build $(GOFLAGS) -trimpath -ldflags '$(LDFLAGS)' -o "$$dir/$(BINARY)$(EXE)" $(PKG) && \
	echo "installed $$dir/$(BINARY)$(EXE)"

.PHONY: uninstall
uninstall: ## Remove ks from $GOBIN (or $GOPATH/bin)
	@dir="$$($(GO) env GOBIN)"; [ -n "$$dir" ] || dir="$$($(GO) env GOPATH)/bin"; \
	rm -f "$$dir/$(BINARY)$(EXE)" && echo "removed $$dir/$(BINARY)$(EXE)"

.PHONY: deploy
deploy: ## Copy bin/ks to $(DEPLOY_DIR) (default ~/git/bin); run make build first
	install -d $(DEPLOY_DIR)
	install -m 0755 $(BIN_DIR)/$(BINARY)$(EXE) $(DEPLOY_DIR)/$(BINARY)$(EXE)
	@echo "deployed $(BINARY) to $(DEPLOY_DIR)"

.PHONY: release
release: ## Cross-compile for all PLATFORMS into ./dist
	@mkdir -p $(DIST_DIR)
	@for p in $(PLATFORMS); do \
		os=$${p%/*}; arch=$${p#*/}; ext=; [ $$os = windows ] && ext=.exe; \
		out=$(DIST_DIR)/$(BINARY)-$(VERSION)-$$os-$$arch$$ext; \
		echo "  $$out"; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch $(GO) build -trimpath -ldflags '$(LDFLAGS)' -o $$out $(PKG) || exit 1; \
	done

# Files shipped in every release archive next to the binary.
DIST_DOCS := README.md CHANGELOG.md LICENSE NOTICE THIRD_PARTY_LICENSES.md

# zip for the Windows archives; Python's zipfile module if zip isn't installed.
ZIP := $(shell command -v zip >/dev/null 2>&1 && echo 'zip -qr' || echo 'python3 -m zipfile -c')

.PHONY: package
package: clean-dist release release-notes ## Build release archives, SHA256SUMS and release notes in ./dist
	@cd $(DIST_DIR) && for f in $(BINARY)-$(VERSION)-*; do \
		base=$${f%.exe}; ext=; [ "$$f" != "$$base" ] && ext=.exe; \
		mkdir -p pkg/$$base && mv $$f pkg/$$base/$(BINARY)$$ext && cp $(addprefix ../,$(DIST_DOCS)) pkg/$$base/ || exit 1; \
		if [ -n "$$ext" ]; then (cd pkg && $(ZIP) ../$$base.zip $$base) && echo "  $(DIST_DIR)/$$base.zip"; \
		else (cd pkg && tar -czf ../$$base.tar.gz $$base) && echo "  $(DIST_DIR)/$$base.tar.gz"; fi || exit 1; \
	done; rm -rf pkg
	@cd $(DIST_DIR) && if command -v sha256sum >/dev/null 2>&1; then sha256sum $(BINARY)-$(VERSION)-*; \
		else shasum -a 256 $(BINARY)-$(VERSION)-*; fi > SHA256SUMS
	@echo "  $(DIST_DIR)/SHA256SUMS"

.PHONY: release-notes
release-notes: ## Write the notes for this version to dist/RELEASE_NOTES.md
	@mkdir -p $(DIST_DIR)
	$(GO) run $(PKG) --release-notes $(VERSION) > $(DIST_DIR)/RELEASE_NOTES.md

.PHONY: clean-dist
clean-dist:
	rm -rf $(DIST_DIR)

.PHONY: docs
docs: licenses ## Regenerate CHANGELOG.md and THIRD_PARTY_LICENSES.md
	$(GO) run $(PKG) --changelog > CHANGELOG.md
	@echo "updated CHANGELOG.md"

.PHONY: licenses
licenses: ## Regenerate THIRD_PARTY_LICENSES.md from the modules compiled into ks
	@GO=$(GO) ./scripts/third-party-licenses.sh THIRD_PARTY_LICENSES.md

.PHONY: version
version: ## Print the version (from internal/version/version.go)
	@echo $(VERSION)

.PHONY: clean
clean: ## Remove build output and coverage files
	rm -rf $(BIN_DIR) $(DIST_DIR) coverage.out coverage.html

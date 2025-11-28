.PHONY: build clean run test test-verbose test-coverage test-race test-package test-models test-database test-indexer test-sync test-config install fmt vet help build-macos build-macos-amd64 build-macos-arm64 build-macos-universal package-macos clean-package

BINARY_NAME=stormindexer
VERSION=0.1.0
BUILD_DIR=build
MACOS_DIR=$(BUILD_DIR)/macos
DMG_NAME=$(BINARY_NAME)-$(VERSION)-macos.dmg
GO=go
BUILD_DATE=$(shell date -u +"%Y-%m-%dT%H:%M:%SZ")
GIT_COMMIT=$(shell git rev-parse --short HEAD 2>/dev/null || echo "unknown")
LDFLAGS=-X github.com/pigeonstorm/stormindexer/internal/version.Version=$(VERSION) \
        -X github.com/pigeonstorm/stormindexer/internal/version.BuildDate=$(BUILD_DATE) \
        -X github.com/pigeonstorm/stormindexer/internal/version.GitCommit=$(GIT_COMMIT) \
        -s -w

build:
	$(GO) build -ldflags="$(LDFLAGS)" -o $(BINARY_NAME) .
	@chmod +x internal/notify/notify.swift 2>/dev/null || true

clean:
	rm -f $(BINARY_NAME)
	rm -f *.db
	rm -f *.sqlite
	rm -f *.sqlite3
	rm -f coverage.out
	rm -f coverage.html

clean-package:
	rm -rf $(BUILD_DIR)
	rm -f *.dmg
	rm -f *.pkg

run: build
	./$(BINARY_NAME)

test:
	$(GO) test ./...

test-verbose:
	$(GO) test ./... -v

test-coverage:
	$(GO) test ./... -cover
	$(GO) test ./... -coverprofile=coverage.out
	$(GO) tool cover -html=coverage.out -o coverage.html
	@echo "Coverage report generated: coverage.html"

test-race:
	$(GO) test ./... -race

test-package:
	@echo "Available packages:"
	@echo "  make test-models     - Test models package"
	@echo "  make test-database   - Test database package"
	@echo "  make test-indexer    - Test indexer package"
	@echo "  make test-sync       - Test sync package"
	@echo "  make test-config     - Test config package"

test-models:
	$(GO) test ./internal/models/... -v

test-database:
	$(GO) test ./internal/database/... -v

test-indexer:
	$(GO) test ./internal/indexer/... -v

test-sync:
	$(GO) test ./internal/sync/... -v

test-config:
	$(GO) test ./internal/config/... -v

install:
	$(GO) install .

fmt:
	$(GO) fmt ./...

vet:
	$(GO) vet ./...

# macOS Build Targets
build-macos-amd64:
	@echo "Building macOS Intel (amd64) binary..."
	@mkdir -p $(MACOS_DIR)/amd64
	GOOS=darwin GOARCH=amd64 $(GO) build -ldflags="$(LDFLAGS)" -o $(MACOS_DIR)/amd64/$(BINARY_NAME) .

build-macos-arm64:
	@echo "Building macOS Apple Silicon (arm64) binary..."
	@mkdir -p $(MACOS_DIR)/arm64
	GOOS=darwin GOARCH=arm64 $(GO) build -ldflags="$(LDFLAGS)" -o $(MACOS_DIR)/arm64/$(BINARY_NAME) .

build-macos-universal: build-macos-amd64 build-macos-arm64
	@echo "Creating universal binary..."
	@mkdir -p $(MACOS_DIR)/universal
	@lipo -create $(MACOS_DIR)/amd64/$(BINARY_NAME) $(MACOS_DIR)/arm64/$(BINARY_NAME) -output $(MACOS_DIR)/universal/$(BINARY_NAME)
	@chmod +x $(MACOS_DIR)/universal/$(BINARY_NAME)
	@echo "Universal binary created: $(MACOS_DIR)/universal/$(BINARY_NAME)"

build-macos: build-macos-universal
	@echo "macOS build complete!"

# macOS Packaging
package-macos: build-macos-universal
	@echo "Creating macOS DMG package for version $(VERSION)..."
	@mkdir -p $(MACOS_DIR)/dmg/$(BINARY_NAME)
	@cp $(MACOS_DIR)/universal/$(BINARY_NAME) $(MACOS_DIR)/dmg/$(BINARY_NAME)/
	@cp README.md $(MACOS_DIR)/dmg/$(BINARY_NAME)/ 2>/dev/null || true
	@cp LICENSE $(MACOS_DIR)/dmg/$(BINARY_NAME)/ 2>/dev/null || true
	@cp logo.svg $(MACOS_DIR)/dmg/$(BINARY_NAME)/ 2>/dev/null || true
	@cp logo-icon.svg $(MACOS_DIR)/dmg/$(BINARY_NAME)/ 2>/dev/null || true
	@mkdir -p $(MACOS_DIR)/dmg/$(BINARY_NAME)/helpers
	@cp internal/notify/notify.swift $(MACOS_DIR)/dmg/$(BINARY_NAME)/helpers/ 2>/dev/null || true
	@chmod +x $(MACOS_DIR)/dmg/$(BINARY_NAME)/helpers/notify.swift 2>/dev/null || true
	@echo "StormIndexer $(VERSION)" > $(MACOS_DIR)/dmg/$(BINARY_NAME)/VERSION.txt
	@echo "" >> $(MACOS_DIR)/dmg/$(BINARY_NAME)/VERSION.txt
	@echo "To install: Copy $(BINARY_NAME) to /usr/local/bin or ~/bin" >> $(MACOS_DIR)/dmg/$(BINARY_NAME)/INSTALL.txt
	@echo "" >> $(MACOS_DIR)/dmg/$(BINARY_NAME)/INSTALL.txt
	@echo "Example:" >> $(MACOS_DIR)/dmg/$(BINARY_NAME)/INSTALL.txt
	@echo "  sudo cp $(BINARY_NAME) /usr/local/bin/" >> $(MACOS_DIR)/dmg/$(BINARY_NAME)/INSTALL.txt
	@echo "  # or" >> $(MACOS_DIR)/dmg/$(BINARY_NAME)/INSTALL.txt
	@echo "  mkdir -p ~/bin && cp $(BINARY_NAME) ~/bin/" >> $(MACOS_DIR)/dmg/$(BINARY_NAME)/INSTALL.txt
	@echo "" >> $(MACOS_DIR)/dmg/$(BINARY_NAME)/INSTALL.txt
	@echo "Note: Make sure rsync is installed:" >> $(MACOS_DIR)/dmg/$(BINARY_NAME)/INSTALL.txt
	@echo "  brew install rsync" >> $(MACOS_DIR)/dmg/$(BINARY_NAME)/INSTALL.txt
	@echo "" >> $(MACOS_DIR)/dmg/$(BINARY_NAME)/INSTALL.txt
	@echo "Logo files:" >> $(MACOS_DIR)/dmg/$(BINARY_NAME)/INSTALL.txt
	@echo "  - logo.svg: Main logo file" >> $(MACOS_DIR)/dmg/$(BINARY_NAME)/INSTALL.txt
	@echo "  - logo-icon.svg: Icon version for app icons" >> $(MACOS_DIR)/dmg/$(BINARY_NAME)/INSTALL.txt
	@hdiutil create -volname "$(BINARY_NAME) $(VERSION)" -srcfolder $(MACOS_DIR)/dmg/$(BINARY_NAME) -ov -format UDZO $(BUILD_DIR)/$(DMG_NAME)
	@echo "DMG created: $(BUILD_DIR)/$(DMG_NAME)"
	@rm -rf $(MACOS_DIR)/dmg

help:
	@echo "StormIndexer Makefile Commands:"
	@echo ""
	@echo "Build:"
	@echo "  make build          - Build the binary"
	@echo "  make install        - Install the binary"
	@echo "  make run            - Build and run the binary"
	@echo ""
	@echo "macOS Packaging:"
	@echo "  make build-macos-amd64      - Build macOS Intel binary"
	@echo "  make build-macos-arm64     - Build macOS Apple Silicon binary"
	@echo "  make build-macos-universal - Build universal binary (Intel + Apple Silicon)"
	@echo "  make build-macos           - Build universal macOS binary"
	@echo "  make package-macos         - Create macOS DMG package"
	@echo ""
	@echo "Testing:"
	@echo "  make test           - Run all tests"
	@echo "  make test-verbose  - Run all tests with verbose output"
	@echo "  make test-coverage  - Run tests with coverage report"
	@echo "  make test-race      - Run tests with race detector"
	@echo "  make test-package   - Show available package-specific test commands"
	@echo ""
	@echo "Package-specific tests:"
	@echo "  make test-models    - Test models package"
	@echo "  make test-database  - Test database package"
	@echo "  make test-indexer   - Test indexer package"
	@echo "  make test-sync      - Test sync package"
	@echo "  make test-config    - Test config package"
	@echo ""
	@echo "Code Quality:"
	@echo "  make fmt            - Format code"
	@echo "  make vet            - Run go vet"
	@echo ""
	@echo "Cleanup:"
	@echo "  make clean          - Remove build artifacts and databases"
	@echo "  make clean-package  - Remove packaging artifacts"


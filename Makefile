.PHONY: build build-all release clean test fmt vet tidy install

BINARY_NAME := tracks
VERSION     := $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
BUILD_TIME  := $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS     := -s -w -X main.Version=$(VERSION) -X main.BuildTime=$(BUILD_TIME)

build:
	@echo "Building $(BINARY_NAME) $(VERSION)..."
	@go build -ldflags="$(LDFLAGS)" -o $(BINARY_NAME) .
	@echo "Built ./$(BINARY_NAME)"

# Cross-compile to dist/ for the 4 release targets. CGO is off so the
# resulting binaries are fully static and don't depend on libc on the
# host they're installed to.
build-all:
	@echo "Building $(BINARY_NAME) $(VERSION) for all platforms..."
	@mkdir -p dist
	@CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -ldflags="$(LDFLAGS)" -o dist/$(BINARY_NAME)-linux-amd64 .
	@CGO_ENABLED=0 GOOS=linux   GOARCH=arm64 go build -ldflags="$(LDFLAGS)" -o dist/$(BINARY_NAME)-linux-arm64 .
	@CGO_ENABLED=0 GOOS=darwin  GOARCH=amd64 go build -ldflags="$(LDFLAGS)" -o dist/$(BINARY_NAME)-darwin-amd64 .
	@CGO_ENABLED=0 GOOS=darwin  GOARCH=arm64 go build -ldflags="$(LDFLAGS)" -o dist/$(BINARY_NAME)-darwin-arm64 .
	@CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -ldflags="$(LDFLAGS)" -o dist/$(BINARY_NAME)-plugin-check-linux-amd64 ./cmd/tracks-plugin-check
	@CGO_ENABLED=0 GOOS=linux   GOARCH=arm64 go build -ldflags="$(LDFLAGS)" -o dist/$(BINARY_NAME)-plugin-check-linux-arm64 ./cmd/tracks-plugin-check
	@CGO_ENABLED=0 GOOS=darwin  GOARCH=amd64 go build -ldflags="$(LDFLAGS)" -o dist/$(BINARY_NAME)-plugin-check-darwin-amd64 ./cmd/tracks-plugin-check
	@CGO_ENABLED=0 GOOS=darwin  GOARCH=arm64 go build -ldflags="$(LDFLAGS)" -o dist/$(BINARY_NAME)-plugin-check-darwin-arm64 ./cmd/tracks-plugin-check
	@# `tracks update` refuses an asset SHA256SUMS doesn't vouch for, so a
	@# release cut by hand from here needs the same file the workflow writes.
	@cd dist && if command -v sha256sum >/dev/null 2>&1; then \
		sha256sum $(BINARY_NAME)-* > SHA256SUMS; \
	else \
		shasum -a 256 $(BINARY_NAME)-* > SHA256SUMS; \
	fi
	@echo "Built all platform binaries + SHA256SUMS in dist/"

release: clean build-all
	@echo "Release artifacts ready in dist/:"
	@ls -la dist/

clean:
	@rm -rf dist/ $(BINARY_NAME)
	@echo "Cleaned build artifacts"

test:
	go test ./...

fmt:
	go fmt ./...

vet:
	go vet ./...

tidy:
	go mod tidy

# `make install` builds and copies the binary to ~/.tracks/tracks, where
# scripts/install.sh puts it. Override DESTDIR to install elsewhere.
DESTDIR ?= $(HOME)/.tracks
install: build
	@mkdir -p $(DESTDIR)
	@# Copy to a new file and rename it over the old one. Overwriting in place
	@# keeps the inode, and macOS then SIGKILLs the binary ("Code Signature
	@# Invalid") because it still holds the old binary's cached signature.
	@cp -f $(BINARY_NAME) $(DESTDIR)/$(BINARY_NAME).new
	@mv -f $(DESTDIR)/$(BINARY_NAME).new $(DESTDIR)/$(BINARY_NAME)
	@echo "Installed $(DESTDIR)/$(BINARY_NAME)"

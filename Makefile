VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)
PREFIX  ?= $(HOME)/.local

.PHONY: build install test lint snapshot clean

build:
	go build -ldflags "$(LDFLAGS)" -o bin/ayca ./cmd/ayca

# Installs to $(PREFIX)/bin (default ~/.local/bin). Deliberately not
# `go install`: version managers such as mise point GOBIN into the
# toolchain's own directory, which makes the binary unavailable elsewhere.
install: build
	install -d "$(PREFIX)/bin"
	install -m 0755 bin/ayca "$(PREFIX)/bin/ayca"
	@echo "installed $(PREFIX)/bin/ayca"

test:
	go test ./...

lint:
	@test -z "$$(gofmt -l .)" || (gofmt -l . && exit 1)
	go vet ./...

# Builds every release archive into dist/ without publishing anything.
snapshot:
	go run github.com/goreleaser/goreleaser/v2@latest release --snapshot --clean

clean:
	rm -rf bin dist

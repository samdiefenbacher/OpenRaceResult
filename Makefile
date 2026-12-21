# OpenRaceResult build targets. Requires Go 1.24+ and Node 20+.
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: all web build run test clean release

all: web build

web:
	cd web && npm ci && npm run build
	touch internal/server/dist/.gitkeep

build:
	go build -ldflags "$(LDFLAGS)" -o bin/openraceresult$(if $(filter windows,$(GOOS)),.exe,) .

run: web
	go run . -data ./.data

test:
	go test ./...
	cd web && npm run check

# Cross-compile every platform into dist/ (macOS .app bundling needs a Mac: scripts/package-macos.sh).
release: web
	mkdir -p dist
	GOOS=windows GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o dist/OpenRaceResult-windows-amd64.exe .
	GOOS=darwin  GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o dist/openraceresult-darwin-arm64 .
	GOOS=darwin  GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o dist/openraceresult-darwin-amd64 .
	GOOS=linux   GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o dist/openraceresult-linux-amd64 .

clean:
	rm -rf bin dist web/.svelte-kit

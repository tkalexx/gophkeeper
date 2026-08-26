.PHONY: build build-server-postgres build-client-all test coverage run-server docker-up clean

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
BUILD_DATE ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
LDFLAGS = -X github.com/tkalexx/gophkeeper/pkg/version.Version=$(VERSION) \
	-X github.com/tkalexx/gophkeeper/pkg/version.BuildDate=$(BUILD_DATE) \
	-X github.com/tkalexx/gophkeeper/pkg/version.Commit=$(COMMIT)

build:
	mkdir -p bin
	go build -ldflags "$(LDFLAGS)" -o bin/gophkeeper-server ./cmd/server
	go build -ldflags "$(LDFLAGS)" -o bin/gophkeeper ./cmd/client

build-server-postgres:
	mkdir -p bin
	go build -tags postgres -ldflags "$(LDFLAGS)" -o bin/gophkeeper-server ./cmd/server

build-client-all:
	mkdir -p bin
	GOOS=linux   GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o bin/gophkeeper-linux-amd64 ./cmd/client
	GOOS=darwin  GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o bin/gophkeeper-darwin-amd64 ./cmd/client
	GOOS=darwin  GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o bin/gophkeeper-darwin-arm64 ./cmd/client
	GOOS=windows GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o bin/gophkeeper-windows-amd64.exe ./cmd/client

test:
	go test ./...

coverage:
	go test ./... -coverprofile=coverage.out
	go tool cover -func=coverage.out | tail -n 1

run-server:
	go run ./cmd/server

docker-up:
	docker compose up -d

clean:
	rm -rf bin coverage.out

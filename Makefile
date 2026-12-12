.PHONY: build test lint fmt run

CGO_ENABLED ?= 0

build:
	CGO_ENABLED=$(CGO_ENABLED) go build -trimpath -ldflags "-s -w" -o .build/tabiletki_bot ./cmd/tabiletki_bot

test:
	go test -race ./...

lint:
	golangci-lint run ./...

fmt:
	gofmt -w .

run:
	go run ./cmd/tabiletki_bot

.PHONY: build test fmt vet check install docs-examples-check docs-examples-sync

build:
	go build ./...

test:
	go test ./...

fmt:
	gofmt -w $(shell find . -name '*.go' -not -path './vendor/*')

vet:
	go vet ./...

check: fmt vet test docs-examples-check

docs-examples-check:
	python3 scripts/sync-go-examples.py --check
	go run ./scripts/verify-go-syntax docs/examples.go.json

docs-examples-sync:
	python3 scripts/sync-go-examples.py

install:
	go install ./cmd/laravel

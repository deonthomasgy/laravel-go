.PHONY: build test fmt vet check install

build:
	go build ./...

test:
	go test ./...

fmt:
	gofmt -w $(shell find . -name '*.go' -not -path './vendor/*')

vet:
	go vet ./...

check: fmt vet test

install:
	go install ./cmd/laravel

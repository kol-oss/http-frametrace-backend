.PHONY: test build run fmt vet tidy

fmt:
	go fmt ./...

vet:
	go vet ./...

test:
	go test ./...

build:
	go build ./...

run:
	go run ./cmd/api

tidy:
	go mod tidy

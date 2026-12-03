.PHONY: build test vet
build:
	go build -trimpath -o bin/pitcrew ./cmd/pitcrew
test:
	go test ./...
vet:
	go vet ./...

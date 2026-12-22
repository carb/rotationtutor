.PHONY: setup test run build

setup:
	./scripts/setup

test:
	go test -tags=with_db ./...

run:
	go run -tags=with_db ./cmd/rotationtutor

build:
	go build -tags=with_db -o bin/rotationtutor ./cmd/rotationtutor

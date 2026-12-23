.PHONY: setup test run build

setup:
	./scripts/setup

test:
	go test -tags=with_db ./...
	node --test scripts/*.test.mjs

run:
	go run -tags=with_db ./cmd/rotationtutor

build:
	go build -tags=with_db -o bin/rotationtutor ./cmd/rotationtutor

test run build: internal/forever/descriptions_gen.json

internal/forever/descriptions_gen.json: scripts/snapshot.go .deps/forever/assets/database/tooltips*.json .deps/forever/ui/sim/talents/trees/*.json
	go run ./scripts/snapshot.go

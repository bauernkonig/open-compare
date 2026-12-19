BIN := bin/opencompare

.PHONY: build fixtures test check clean

build: fixtures
	go build -o $(BIN) ./cmd/opencompare

fixtures:
	go run ./cmd/genfixtures

test: fixtures
	go test ./...

# CI parity: fmt check, vet, fixtures, tests.
check:
	@test -z "$$(gofmt -l .)" || (gofmt -l .; exit 1)
	go vet ./...
	go run ./cmd/genfixtures
	go test ./...

clean:
	rm -rf bin/ build/ frontend/dist frontend/node_modules

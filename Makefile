BIN := bin/opencompare

# GUI (Phase 3, Wails v2): needs CGO and the `wails` build tag, so it is
# kept out of `make check` / the CGO_ENABLED=0 CLI matrix. Install the
# v2 CLI with: go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.4
# (brew's wails formula is v3 — do not use it).
.PHONY: build fixtures test check clean gui gui-test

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

gui-test:
	cd frontend && npm ci && npm test

gui: gui-test
	cd frontend && npm run build
	CGO_ENABLED=1 ~/go/bin/wails build -tags wails -platform darwin/arm64

clean:
	rm -rf bin/ build/ frontend/dist frontend/node_modules

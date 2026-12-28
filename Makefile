.PHONY: run build test race vet fmt check sandbox

run:
	go run ./cmd/harness $(ARGS)

build:
	go build -o bin/harness ./cmd/harness

test:
	go test ./...

race:
	go test -race ./...

vet:
	go vet ./...

fmt:
	go fmt ./...

check: vet test race build
	@test -z "$$(gofmt -l cmd internal)" || { gofmt -l cmd internal; exit 1; }

sandbox:
	HARNESS_TEST_SANDBOX=1 go test -count=1 -run '^TestSandboxHarness$$' -v ./internal/improve

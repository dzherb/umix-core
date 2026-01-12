.PHONY: run-dev
run-dev:
	@docker-compose up -d
	@go tool air -c .air.toml -- --config=./configs/config.dev.json

.PHONY: test-fast
test-fast:
	@go test -short -count=1 ./...

.PHONY: test
test:
	@go test -count=1 ./...

.PHONY: lint
lint:
	@golangci-lint run

.PHONY: fmt
fmt:
	@golangci-lint fmt
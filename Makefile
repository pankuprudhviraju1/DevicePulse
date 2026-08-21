.PHONY: run test test-race vet demo up down
run:
	go run ./cmd/api
test:
	go test ./...
test-race:
	go test -race ./...
vet:
	go vet ./...
up:
	docker compose up --build -d
down:
	docker compose down
demo:
	go run ./cmd/simulator --devices=100 --concurrency=20


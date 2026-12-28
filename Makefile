.PHONY: test lint build

test:
	go test -race ./...

lint:
	@out="$$(gofmt -l .)"; if [ -n "$$out" ]; then echo "$$out"; exit 1; fi
	go vet ./...
	golangci-lint run

build:
	if [ -d cmd/palco ]; then go build -o bin/palco ./cmd/palco; else go build ./...; fi

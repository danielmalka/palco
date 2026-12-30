.PHONY: test lint build release

test:
	go test -race ./...

lint:
	@out="$$(gofmt -l .)"; if [ -n "$$out" ]; then echo "$$out"; exit 1; fi
	go vet ./...
	golangci-lint run

build:
	if [ -d cmd/palco ]; then go build -o bin/palco ./cmd/palco; else go build ./...; fi

# Static linux/amd64 archive and its checksum, in dist/.
RELEASE := palco-linux-amd64
release:
	rm -rf dist
	mkdir -p dist/$(RELEASE)
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o dist/$(RELEASE)/palco ./cmd/palco
	cp LICENSE THIRD_PARTY_NOTICES.md dist/$(RELEASE)/
	tar -C dist --owner=0 --group=0 -czf dist/$(RELEASE).tar.gz $(RELEASE)
	rm -rf dist/$(RELEASE)
	cd dist && sha256sum $(RELEASE).tar.gz > SHA256SUMS

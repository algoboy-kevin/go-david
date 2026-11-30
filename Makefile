# Thin wrapper. Build settings live in .goreleaser.yaml; the release path is scripts/release.sh.
.PHONY: build test release snapshot

build:
	GOFLAGS=-mod=readonly go build -o david ./cmd/david

test:
	GOFLAGS=-mod=readonly go test -p 1 -count=1 ./...

release:
	scripts/release.sh

snapshot:
	scripts/release.sh --snapshot

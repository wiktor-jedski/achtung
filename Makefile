SHELL := /bin/bash
.DEFAULT_GOAL := build

GO := $(shell find internal cmd -name '*.go' ! -name '*_test.go' ! -name '*.pb.go')
WEB := $(shell find web -type f ! -path 'web/src/wire/*') vite.config.ts licenses/protobuf-es.txt
WIRE := internal/wire/arena.pb.go web/src/wire/arena_pb.ts

.PHONY: dev run build test e2e lint bench generate image

node_modules/.deps: package.json package-lock.json
	npm ci --no-audit --no-fund --ignore-scripts
	touch $@

bin/protoc-gen-go: go.mod go.sum
	go build -o $@ google.golang.org/protobuf/cmd/protoc-gen-go

$(WIRE) &: proto/arena.proto buf.gen.yaml bin/protoc-gen-go node_modules/.deps
	npm run generate

generate: $(WIRE)

dist/index.html: $(WIRE) $(WEB)
	npm run build

bin/achtung: dist/index.html main.go $(GO)
	CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o $@ .

build: bin/achtung

dev: dist/index.html
	node scripts/dev.mjs

test: generate
	go test -race ./internal/... ./cmd/...

e2e: build
	npm run e2e

lint: dist/index.html
	go vet ./...
	test -z "$$(gofmt -l main.go internal cmd)"
	npm run check
	npx --yes markdownlint-cli2@0.24.2 "**/*.md" "!node_modules/**"

bench: generate
	go test ./internal/... -run '^$$' -bench . -benchmem

image:
	docker build --platform linux/amd64 -t achtung:local .

run: image
	docker run --rm --read-only --cap-drop=ALL -p 127.0.0.1:8080:8080 achtung:local

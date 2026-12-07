VERSION ?=
OUTPUT ?= bin/iuv

.PHONY: build vet test fmt check clean
build:
	go build -trimpath -ldflags '-s -w -X github.com/zhaoblake/iuv/internal/version.release=$(VERSION)' -o "$(OUTPUT)" ./cmd/iuv

vet:
	go vet ./...

test:
	go test -race ./...

fmt:
	gofmt -w $$(find . -name '*.go' -not -path './vendor/*')

check: test vet
	@test -z "$$(gofmt -l $$(find . -name '*.go' -not -path './vendor/*'))" || (echo 'Please run make fmt'; exit 1)

clean:
	rm -rf bin

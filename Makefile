.PHONY: build linux test clean

BINARY  := lazysvn
DIST    := dist
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -X main.version=$(VERSION)

build:
	go build -ldflags="$(LDFLAGS)" -o $(BINARY) ./cmd/lazysvn

linux:
	mkdir -p $(DIST)
	GOOS=linux GOARCH=amd64 CGO_ENABLED=0 \
		go build -ldflags="-s -w $(LDFLAGS)" -o $(DIST)/$(BINARY)-linux-amd64 ./cmd/lazysvn

test:
	go test -race ./...

clean:
	rm -rf $(BINARY) $(DIST)

BINARY := snapkeep
MODULE := github.com/Muntader/snapkeep
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -X $(MODULE)/cmd.version=$(VERSION)

.PHONY: all build test vet clean install

all: vet test build

build:
	go build -ldflags "$(LDFLAGS)" -o $(BINARY) .

install:
	go install -ldflags "$(LDFLAGS)" .

test:
	go test ./...

vet:
	go vet ./...

clean:
	rm -f $(BINARY)

BINARY   := caesar
CMD      := ./cmd/caesar
VERSION  ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS  := -ldflags "-X main.version=$(VERSION)"

.PHONY: build run test lint tidy clean

build:
	go build $(LDFLAGS) -o $(BINARY) $(CMD)

run:
	go run $(LDFLAGS) $(CMD)

test:
	go test ./...

lint:
	golangci-lint run ./...

tidy:
	go mod tidy

clean:
	rm -f $(BINARY)

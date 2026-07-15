BINARY := impromptu
VERSION := 0.1.0
GOBIN := $(shell go env GOPATH)/bin
PREFIX := /usr/local

.PHONY: all build install uninstall test vet clean run

all: build

build:
	@mkdir -p bin
	go build -ldflags "-s -w -X main.version=$(VERSION)" -o bin/$(BINARY) .

install: build
	@echo "Installing $(BINARY) to $(DESTDIR)$(PREFIX)/bin"
	@mkdir -p $(DESTDIR)$(PREFIX)/bin
	@cp bin/$(BINARY) $(DESTDIR)$(PREFIX)/bin/$(BINARY)
	@chmod +x $(DESTDIR)$(PREFIX)/bin/$(BINARY)

install-user: build
	@echo "Installing $(BINARY) to $(GOBIN)"
	@mkdir -p $(GOBIN)
	@cp bin/$(BINARY) $(GOBIN)/$(BINARY)
	@chmod +x $(GOBIN)/$(BINARY)

uninstall:
	@rm -f $(DESTDIR)$(PREFIX)/bin/$(BINARY)
	@rm -f $(GOBIN)/$(BINARY)

test:
	go test ./... -count=1

vet:
	go vet ./...

clean:
	@rm -rf bin
	@go clean ./...

run: build
	./bin/$(BINARY)

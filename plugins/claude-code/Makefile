PREFIX        ?= $(HOME)/.local
VERSION       ?= dev
BIN           := blanc-plugin-claude
BINDIR        ?= bin
DIST          ?= dist
GOOS          ?= $(shell go env GOOS)
GOARCH        ?= $(shell go env GOARCH)
ARCHIVE        = $(BIN)_$(VERSION)_$(GOOS)_$(GOARCH)
BLANC_E2E_BIN ?= $(CURDIR)/bin/blanc

.PHONY: build package test vet e2e install uninstall clean

build:
	@mkdir -p $(BINDIR)
	go build -ldflags "-X main.version=$(VERSION)" -o $(BINDIR)/$(BIN) ./cmd/$(BIN)

package:
	rm -rf $(DIST)/$(ARCHIVE) $(DIST)/$(ARCHIVE).tar.gz
	GOOS=$(GOOS) GOARCH=$(GOARCH) CGO_ENABLED=0 $(MAKE) build BINDIR=$(DIST)/$(ARCHIVE)
	install -m 0644 README.md $(DIST)/$(ARCHIVE)
	tar -C $(DIST) -czf $(DIST)/$(ARCHIVE).tar.gz $(ARCHIVE)
	@echo "packaged $(DIST)/$(ARCHIVE).tar.gz"

test:
	go test -race ./...

vet:
	gofmt -l . | (! grep .)
	go vet ./...

e2e:
	@mkdir -p bin
	go build -C ../.. -o $(BLANC_E2E_BIN) ./cmd/blanc
	BLANC_E2E_BIN=$(BLANC_E2E_BIN) go test -count=1 ./e2e

install: build
	install -d $(PREFIX)/bin
	install -m 0755 bin/$(BIN) $(PREFIX)/bin

uninstall:
	rm -f $(PREFIX)/bin/$(BIN)

clean:
	rm -rf bin $(DIST)

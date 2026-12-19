PREFIX  ?= $(HOME)/.local
VERSION ?= dev
BINDIR  ?= bin
DIST    ?= dist
GOOS    ?= $(shell go env GOOS)
GOARCH  ?= $(shell go env GOARCH)
ARCHIVE  = blanc_$(VERSION)_$(GOOS)_$(GOARCH)
MODULE  := github.com/zion-off/blanc
LDFLAGS := -X main.version=$(VERSION) -X $(MODULE)/internal/store/external.ClientVersion=$(VERSION)
BINS    := blanc blanc-store-sqlite blanc-store-check

.PHONY: build package test vet portability man-lint shellcheck test-install install uninstall clean

build:
	@mkdir -p $(BINDIR)
	@for b in $(BINS); do go build -ldflags "$(LDFLAGS)" -o $(BINDIR)/$$b ./cmd/$$b; done

package:
	rm -rf $(DIST)/$(ARCHIVE) $(DIST)/$(ARCHIVE).tar.gz
	GOOS=$(GOOS) GOARCH=$(GOARCH) CGO_ENABLED=0 $(MAKE) build BINDIR=$(DIST)/$(ARCHIVE)
	install -m 0644 man/blanc.1 README.md $(DIST)/$(ARCHIVE)
	tar -C $(DIST) -czf $(DIST)/$(ARCHIVE).tar.gz $(ARCHIVE)
	@echo "packaged $(DIST)/$(ARCHIVE).tar.gz"

test:
	go test -race -p 4 ./...

vet:
	gofmt -l . | (! grep .)
	go vet ./...

portability:
	@for os in darwin windows; do GOOS=$$os GOARCH=amd64 go vet ./... || exit 1; done
	@GOOS=plan9 GOARCH=amd64 go vet ./internal/hooks/ ./internal/proc/ ./internal/plugins/

man-lint:
	{ groff -man -ww -z man/blanc.1 2>&1 || echo "groff exited with status $$?"; } | (! grep .)

shellcheck:
	shellcheck install.sh scripts/test-install.sh

test-install:
	sh scripts/test-install.sh

install: build
	install -d $(PREFIX)/bin $(PREFIX)/share/man/man1
	install -m 0755 $(addprefix bin/,$(BINS)) $(PREFIX)/bin
	install -m 0644 man/blanc.1 $(PREFIX)/share/man/man1/blanc.1

uninstall:
	rm -f $(addprefix $(PREFIX)/bin/,$(BINS)) $(PREFIX)/share/man/man1/blanc.1

clean:
	rm -rf bin $(DIST)

PREFIX  ?= $(HOME)/.local
VERSION ?= dev
MODULE  := github.com/zion-off/blanc
LDFLAGS := -X main.version=$(VERSION) -X $(MODULE)/internal/store/external.ClientVersion=$(VERSION)
BINS    := blanc blanc-store-sqlite blanc-store-check

.PHONY: build test vet portability man-lint install uninstall clean

build:
	@mkdir -p bin
	@for b in $(BINS); do go build -ldflags "$(LDFLAGS)" -o bin/$$b ./cmd/$$b; done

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

install: build
	install -d $(PREFIX)/bin $(PREFIX)/share/man/man1
	install -m 0755 $(addprefix bin/,$(BINS)) $(PREFIX)/bin
	install -m 0644 man/blanc.1 $(PREFIX)/share/man/man1/blanc.1

uninstall:
	rm -f $(addprefix $(PREFIX)/bin/,$(BINS)) $(PREFIX)/share/man/man1/blanc.1

clean:
	rm -rf bin

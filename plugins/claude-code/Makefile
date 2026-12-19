PREFIX        ?= $(HOME)/.local
VERSION       ?= dev
BIN           := blanc-plugin-claude
BLANC_E2E_BIN ?= $(CURDIR)/bin/blanc

.PHONY: build test vet e2e install uninstall clean

build:
	@mkdir -p bin
	go build -ldflags "-X main.version=$(VERSION)" -o bin/$(BIN) ./cmd/$(BIN)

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
	rm -rf bin

SRC := $(shell find . -type f -name '*.go' -print) go.mod

.PHONY: fmt clean install-fish

BINDIR := bin
BINARY := $(BINDIR)/obrol
FISH_COMPLETIONS_DIR ?= $(HOME)/.config/fish/completions

bin/obrol: $(SRC)
	@mkdir -p $(BINDIR)
	go build -o $(BINARY) ./cmd/obrol.go

fmt:
	go fmt ./...

clean:
	rm -rf $(BINDIR)

install-fish:
	mkdir -p $(FISH_COMPLETIONS_DIR)
	cp completions/obrol.fish $(FISH_COMPLETIONS_DIR)/
	@echo "Fish completion installed to $(FISH_COMPLETIONS_DIR)/obrol.fish"
	@echo "To enable in your current fish session, run:"
	@echo "  source $(FISH_COMPLETIONS_DIR)/obrol.fish"

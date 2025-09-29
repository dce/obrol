SRC := $(shell find . -type f -name '*.go' -print) go.mod

BINDIR := bin
BINARY := $(BINDIR)/obrol

bin/obrol: $(SRC)
	@mkdir -p $(BINDIR)
	go build -o $(BINARY) ./cmd/obrol.go

fmt:
	go fmt ./...

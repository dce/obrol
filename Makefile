.PHONY: build clean

BINDIR := bin
BINARY := $(BINDIR)/obrol

build:
	mkdir -p $(BINDIR)
	go build -o $(BINARY) ./cmd/obrol.go

clean:
	rm -rf $(BINDIR)

fmt:
	gofmt -w internal
	gofmt -w cmd

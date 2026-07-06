MODULE  := floptools
CMD     := cmd/floptool
BIN     := floptool

.PHONY: all build test clean install

all: build

build:
	go build -o $(BIN) ./$(CMD)

test:
	go test ./...

clean:
	rm -f $(BIN)

install: build
	cp $(BIN) $(GOPATH)/bin/$(BIN)

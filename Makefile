MODULE  := floptools
CMD     := cmd/floptool
BIN     := floptool
VERSION ?= dev
LDFLAGS := -ldflags "-X main.version=$(VERSION)"

.PHONY: all build test clean install release

all: build

build:
	go build $(LDFLAGS) -o $(BIN) ./$(CMD)

test:
	go test ./...

clean:
	rm -f $(BIN)

install: build
	cp $(BIN) $(GOPATH)/bin/$(BIN)

release:
	GOOS=linux   GOARCH=amd64 go build $(LDFLAGS) -o $(BIN)-linux-amd64 ./$(CMD)
	GOOS=linux   GOARCH=arm64 go build $(LDFLAGS) -o $(BIN)-linux-arm64 ./$(CMD)
	GOOS=darwin  GOARCH=amd64 go build $(LDFLAGS) -o $(BIN)-darwin-amd64 ./$(CMD)
	GOOS=darwin  GOARCH=arm64 go build $(LDFLAGS) -o $(BIN)-darwin-arm64 ./$(CMD)
	GOOS=windows GOARCH=amd64 go build $(LDFLAGS) -o $(BIN)-windows-amd64.exe ./$(CMD)

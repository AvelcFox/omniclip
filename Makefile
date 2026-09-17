.PHONY: all build-windows build-linux clean

LDFLAGS = -ldflags="-s -w"

all: build-windows build-linux

build-windows:
	@echo "Building for Windows (x86_64)..."
	GOOS=windows GOARCH=amd64 go build $(LDFLAGS) -o bin/omniclip-client.exe cmd/client/main.go
	GOOS=windows GOARCH=amd64 go build $(LDFLAGS) -o bin/omniclip-server.exe cmd/server/main.go

build-linux:
	@echo "Building for Linux (x86_64)..."
	GOOS=linux GOARCH=amd64 go build $(LDFLAGS) -o bin/omniclip-client cmd/client/main.go
	GOOS=linux GOARCH=amd64 go build $(LDFLAGS) -o bin/omniclip-server cmd/server/main.go

clean:
	rm -rf bin/

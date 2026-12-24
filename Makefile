.PHONY: fmt build test install-local

fmt:
	go fmt ./...

build:
	go build -o git-switch-interactive cmd/main.go

test:
	go test ./...

install: build
	mkdir -p "$(HOME)/go/bin"
	mv ./git-switch-interactive "$(HOME)/go/bin/"

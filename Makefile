.PHONY: fmt
fmt:
	go fmt ./...

.PHONY: build
build:
	go build -o git-switch-interactive cmd/main.go

.PHONY: test
test:
	go test ./...

.PHONY: install
install: build
	mv ./git-switch-interactive "$(HOME)/go/bin/"

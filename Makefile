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
	mkdir -p "$(HOME)/go/bin"
	mv ./git-switch-interactive "$(HOME)/go/bin/"

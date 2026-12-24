# README

A simple tool to interactively switch (and delete) git branches.

## Usage

![usage demonstration](./usage.mov)

## Installation

```sh
go install github.com/yusukemorita/git-switch-interactive@latest
```

or build binary locally to the current directory

```sh
make build
```

or build binary locally and move to $HOME/go/bin

```sh
make install
```

## Releasing a new version

```
git tag v0.1.2
git push origin v0.1.2
```

## Thanks

- [Writing an interactive CLI menu in Golang](https://medium.com/@nexidian/writing-an-interactive-cli-menu-in-golang-d6438b175fb6) was a huge help, thanks @Nexidian !

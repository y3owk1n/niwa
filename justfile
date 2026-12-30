# List the recipes.
default:
    @just --list

# Build bin/niwa.
build:
    go build -o bin/niwa .

# Format the Go code.
fmt:
    gofumpt -w .

# Everything that CI checks.
check:
    test -z "$(gofumpt -l .)"
    golangci-lint run
    go test ./...
    oku manifest lint oku.pkg.toml niwa-main.toml .oku/*.toml
    just build

# Test a small tool on the plain Fedora machine.
e2e: build
    cd examples/hello && ../../bin/niwa check

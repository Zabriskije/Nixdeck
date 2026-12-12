# The Go packages: web/ holds node_modules, which `./...` would walk into.
go := "./cmd/... ./internal/..."

# List the recipes
default:
    @just --list

# Install the front end's packages (once, and after a pull that changes them)
install:
    cd web && pnpm install

# Go server on 127.0.0.1:9898 and Vite on localhost:5173, which passes /api to it
[parallel]
dev: dev-api dev-web

# Go server only
dev-api:
    go run ./cmd/sysdeck

# Vite only
dev-web:
    cd web && pnpm dev

# Front end into internal/ui/dist, then one binary in bin/
build:
    cd web && pnpm build
    go build -o bin/sysdeck ./cmd/sysdeck

# Tests
test:
    go test {{go}}

# Format, vet, lint and type checks, Go and front end
check:
    @out="$(gofmt -l cmd internal)"; if [ -n "$out" ]; then echo "Not formatted (just fmt):"; echo "$out"; exit 1; fi
    go vet {{go}}
    golangci-lint run {{go}}
    cd web && pnpm check && pnpm lint && pnpm format:check

# Format everything
fmt:
    gofmt -w cmd internal
    cd web && pnpm format

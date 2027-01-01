# Personal settings, such as NIXDECK_TEST_VM_HOST, live in .env (not tracked).
set dotenv-load
set positional-arguments

# The Go packages: web/ holds node_modules, which `./...` would walk into.
go := "./cmd/... ./internal/..."

# Away from Linux there is no systemd: the dev server shows made-up services.
demo := if os() == "linux" { "" } else { "-demo" }

# List the recipes
default:
    @just --list

# Install the front end's packages (once, and after a pull that changes them)
install:
    cd web && pnpm install

# Go server on 127.0.0.1:9898 and Vite on localhost:5173, which passes /api to it; both stop when either does
dev *vite:
    #!/usr/bin/env bash
    set -uo pipefail
    trap 'trap - EXIT; kill 0 2>/dev/null' EXIT
    trap 'exit 1' INT TERM
    just dev-api & api=$!
    just dev-web {{vite}} & web=$!
    while kill -0 $api 2>/dev/null && kill -0 $web 2>/dev/null; do sleep 1; done

# Built then run, not `go run`: on Ctrl+C that exits 1 even when the server stops cleanly.
# Go server only (with -demo away from Linux), signed in with NIXDECK_DEV_PASSWORD from .env
dev-api:
    #!/usr/bin/env bash
    set -euo pipefail
    go build -o bin/nixdeck ./cmd/nixdeck
    mkdir -p bin/dev
    args=({{demo}} -state-dir bin/dev)
    if [ "${NIXDECK_DEV_PASSWORD:-}" = none ]; then
        args+=(-auth none)
    elif [ "${NIXDECK_DEV_PASSWORD:-}" = proxy ]; then
        # Vite sends the user, as a proxy in front would; its sign-out page is this one again.
        args+=(-auth proxy -proxy-logout /)
    elif [ -n "${NIXDECK_DEV_PASSWORD:-}" ]; then
        # Hashed again only when it changes: a new hash would sign the browser out.
        if [ "$(cat bin/dev/declared.txt 2>/dev/null)" != "$NIXDECK_DEV_PASSWORD" ]; then
            printf '%s\n' "$NIXDECK_DEV_PASSWORD" | bin/nixdeck hash-password > bin/dev/declared.new
            mv bin/dev/declared.new bin/dev/declared
            printf '%s' "$NIXDECK_DEV_PASSWORD" > bin/dev/declared.txt
        fi
        args+=(-password-file bin/dev/declared)
    fi
    if [ -n "${NIXDECK_DEV_SETTINGS:-}" ]; then
        args+=(-settings "$NIXDECK_DEV_SETTINGS")
    fi
    exec bin/nixdeck "${args[@]}"

# As dev, with Vite open to the local network, to try it from a phone: open the Network address it prints
dev-lan:
    @just dev --host

# Vite only
dev-web *vite:
    cd web && pnpm dev {{vite}}

# Front end into internal/ui/dist, then one binary in bin/
build: build-web
    go build -o bin/nixdeck ./cmd/nixdeck

# Front end into internal/ui/dist
build-web:
    cd web && pnpm build

# Build the app here and copy it, without the source, to NIXDECK_DEPLOY_DIR on the SSH host NIXDECK_DEPLOY_HOST (.env)
deploy: _deploy-set build-web
    nix/deploy.sh "$NIXDECK_DEPLOY_HOST" "$NIXDECK_DEPLOY_DIR"

_deploy-set:
    @[ -n "${NIXDECK_DEPLOY_HOST:-}" ] && [ -n "${NIXDECK_DEPLOY_DIR:-}" ] || { echo "Set NIXDECK_DEPLOY_HOST and NIXDECK_DEPLOY_DIR in .env (.env.example says how)"; exit 1; }

# Tests, Go and front end
test:
    go test {{go}}
    cd web && pnpm test

# Browser tests (Playwright, in web/e2e/) on the binary built now, with the demo's data and their own server on 9897
test-e2e *args: build
    cd web && pnpm exec playwright test "$@"

# The built app on the browser tests' data (web/e2e/data/, made if missing), on 127.0.0.1:9897: a sandbox to try a change
dev-test: build
    cd web && node e2e/data.ts --if-missing --serve

# NixOS VM tests, on Linux with Nix: here, or on an SSH host (argument or NIXDECK_TEST_VM_HOST),
# NIXDECK_TEST_VM_JOBS tests at once (2 by default; each starts up to three VMs), compiling the app
# on NIXDECK_TEST_VM_CORES cores (as Nix is set by default)
test-vm host=env("NIXDECK_TEST_VM_HOST", ""):
    #!/usr/bin/env bash
    set -euo pipefail
    host='{{host}}'
    limits="--max-jobs ${NIXDECK_TEST_VM_JOBS:-2}${NIXDECK_TEST_VM_CORES:+ --cores $NIXDECK_TEST_VM_CORES}"
    if [ -z "$host" ]; then
        [ "$(uname -s)" = Linux ] && command -v nix >/dev/null || { echo "The VM tests need Linux with Nix: run 'just test-vm <ssh host>' or set NIXDECK_TEST_VM_HOST in .env"; exit 1; }
        exec nix flake check -L $limits
    fi
    nix/on-host.sh "$host" "nix flake check -L $limits path:."

# Write in nix/package.nix the hashes of the Go modules and the front end's packages (after go.mod
# or pnpm-lock.yaml changes), as Nix finds them: on Linux with Nix, here or on an SSH host
# (argument or NIXDECK_TEST_VM_HOST)
deps-hash host=env("NIXDECK_TEST_VM_HOST", ""):
    #!/usr/bin/env bash
    set -euo pipefail
    host='{{host}}'
    if [ -z "$host" ] && ! { [ "$(uname -s)" = Linux ] && command -v nix >/dev/null; }; then
        echo "The hashes need Linux with Nix: run 'just deps-hash <ssh host>' or set NIXDECK_TEST_VM_HOST in .env"; exit 1
    fi
    # Without a hash, Nix fetches the dependencies and says theirs: each build's line, by its marker.
    out=$(nix/on-host.sh "$host" "perl -pi -e 's/(vendorHash|hash) = \".*\";/\$1 = \"\";/' nix/package.nix
        echo '>>> go'; nix build --no-link path:.#default.goModules 2>&1
        echo '>>> pnpm'; nix build --no-link path:.#default.web.pnpmDeps 2>&1
        true")
    for dep in go:vendorHash pnpm:hash; do
        hash=$(printf '%s\n' "$out" | sed -n "/^>>> ${dep%%:*}\$/,/^>>> /s/^ *got: *//p" | tail -1)
        [ -n "$hash" ] || { printf '%s\n' "$out"; echo "Nix did not say the hash of ${dep%%:*}."; exit 1; }
        perl -pi -e "s|\b${dep#*:} = \".*\";|${dep#*:} = \"$hash\";|" nix/package.nix
        echo "${dep#*:} = $hash"
    done

# Write OPTIONS.md from the NixOS module's options (after one changes), with Nix: here, or on an SSH host
# (argument or NIXDECK_TEST_VM_HOST)
options host=env("NIXDECK_TEST_VM_HOST", ""):
    #!/usr/bin/env bash
    set -euo pipefail
    host='{{host}}'
    if [ -z "$host" ] && ! command -v nix >/dev/null; then
        echo "The options need Nix: run 'just options <ssh host>' or set NIXDECK_TEST_VM_HOST in .env"; exit 1
    fi
    out=$(nix/on-host.sh "$host" "nix eval --raw --file nix/options.nix")
    printf '%s\n' "$out" > OPTIONS.md

# Format, vet, lint and type checks, Go and front end
check:
    @out="$(gofmt -l cmd internal)"; if [ -n "$out" ]; then echo "Not formatted (just fmt):"; echo "$out"; exit 1; fi
    go vet {{go}}
    golangci-lint run {{go}}
    cd web && pnpm check && pnpm lint && pnpm format:check && node scripts/licenses.ts --check

# Write the licenses of all the app ships, which the About page opens (after a dependency changes)
licenses:
    cd web && node scripts/licenses.ts

# Write the browser's and the apps' icons in web/static/ (after web/src/lib/assets/brand/nixdeck-favicon.svg changes)
favicon:
    cd web && node scripts/favicon.ts

# Format everything
fmt:
    gofmt -w cmd internal
    cd web && pnpm format

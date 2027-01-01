#!/usr/bin/env bash
# Builds the app's binary for a Linux machine, with the front end built already, as the package
# would: the one a deploy copies and a release publishes.
# Usage: nix/binary.sh <x86_64 or aarch64> <file>
set -euo pipefail
case "$1" in
	x86_64) arch=amd64 ;;
	aarch64) arch=arm64 ;;
	*) echo "Nixdeck is not built for $1." >&2; exit 1 ;;
esac
CGO_ENABLED=0 GOOS=linux GOARCH=$arch go build -trimpath -ldflags "-s -w" -o "$2" ./cmd/nixdeck

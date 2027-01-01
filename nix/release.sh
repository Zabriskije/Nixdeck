#!/usr/bin/env bash
# Builds the binaries of a release, with the front end built already, and writes nix/release.json:
# where each will be and its hash, for the package to download it. Only the branch `stable` and the
# releases' tags have that file.
# Usage: nix/release.sh <address the binaries will be under> <folder to put them in>
set -euo pipefail
url=$1
out=$2

mkdir -p "$out"
entries=
for machine in x86_64 aarch64; do
	name=nixdeck-$machine-linux
	nix/binary.sh "$machine" "$out/$name"
	hash=sha256-$(openssl dgst -sha256 -binary "$out/$name" | openssl base64 -A)
	entries+="${entries:+,}
  \"$machine-linux\": { \"url\": \"$url/$name\", \"hash\": \"$hash\" }"
done
printf '{%s\n}\n' "$entries" > nix/release.json

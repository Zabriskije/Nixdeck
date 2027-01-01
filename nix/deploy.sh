#!/usr/bin/env bash
# Builds the app here and copies it, with what NixOS needs to install it and none of the source,
# to a folder on an SSH host, for its flake to use as `path:<folder>`. The front end is built
# already.
# Usage: nix/deploy.sh <host> <folder there, from the home folder or absolute>
set -euo pipefail
host=$1
dir=$2

machine=$(ssh "$host" uname -m)

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$tmp/nix" "$tmp/prebuilt/$machine-linux"
cp flake.nix flake.lock "$tmp"
cp nix/*.nix "$tmp/nix"
nix/binary.sh "$machine" "$tmp/prebuilt/$machine-linux/nixdeck"

# Only over an earlier deploy or into an empty folder: another flake there would be overwritten.
into=$(printf '%q' "$dir")
nix/pack.sh -C "$tmp" -cf - flake.nix flake.lock nix prebuilt | ssh "$host" "
	mkdir -p $into && cd $into || exit 1
	if [ ! -d prebuilt ] && [ -n \"\$(ls -A)\" ]; then
		echo \"\$PWD on \$(uname -n) holds something else: empty it, or set another NIXDECK_DEPLOY_DIR in .env\" >&2
		exit 1
	fi
	tar -xf - && echo \"Copied to \$PWD on \$(uname -n). There, update the flake's input and rebuild.\""

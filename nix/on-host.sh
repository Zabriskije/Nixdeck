#!/usr/bin/env bash
# Runs a command on a copy of the working tree (as git sees it: untracked files too, ignored ones
# not), on an SSH host, or here without one, in a temporary folder deleted at the end.
# Usage: nix/on-host.sh <host or ''> <command, run in the copy by bash>
set -euo pipefail
host=$1
cmd=$2

# macOS's tar would add its metadata, which GNU tar warns about.
bsd=()
case "$(tar --version)" in *bsdtar*) bsd=(--no-xattrs --no-mac-metadata) ;; esac
tree() {
	git ls-files -z -co --exclude-standard | while IFS= read -r -d '' f; do [ -e "$f" ] && printf '%s\0' "$f"; done \
		| COPYFILE_DISABLE=1 tar "${bsd[@]}" --null -T - -cf -
}

if [ -z "$host" ]; then
	dir=$(mktemp -d)
	trap 'rm -rf "$dir"' EXIT
	tree | tar -xf - -C "$dir"
	cd "$dir" && bash -c "$cmd"
	exit
fi

# One SSH connection for the whole run: a password is asked once.
sock=$(mktemp -d /tmp/sysdeck-ssh.XXXXXX)
remote() { ssh -o ControlMaster=auto -o ControlPath="$sock/c" -o ControlPersist=yes "$host" "$@"; }
cleanup() {
	[ -n "${dir:-}" ] && remote rm -rf "$dir"
	ssh -o ControlPath="$sock/c" -O exit "$host" 2>/dev/null
	rm -rf "$sock"
}
trap cleanup EXIT
dir=$(remote mktemp -d)
tree | remote tar -xf - -C "$dir"
remote "cd $dir && bash -c $(printf '%q' "$cmd")"

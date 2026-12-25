#!/usr/bin/env bash
# tar, without the metadata macOS's would add, which GNU tar warns about.
set -euo pipefail
bsd=()
case "$(tar --version)" in *bsdtar*) bsd=(--no-xattrs --no-mac-metadata) ;; esac
COPYFILE_DISABLE=1 exec tar ${bsd[@]+"${bsd[@]}"} "$@"

#!/bin/sh
# Build an immutable release and update the static release index.
set -eu
project_root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd -P)
exec python3 "$project_root/Scripts/packaging/package-release.py" "$@"

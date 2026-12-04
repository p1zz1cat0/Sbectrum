#!/bin/sh
# Build a release and upload it to a static site. Upload the version first and switch stable last.
set -eu
[ "$#" -eq 2 ] || { echo "usage: publish-release.sh <version> <[host:]site-directory>" >&2; exit 1; }
version=$1
target=${2%/}
project_root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd -P)
cd "$project_root"
git diff --quiet HEAD -- || { echo "commit tracked changes before a release" >&2; exit 1; }
mkdir -p .build
stage=$(mktemp -d "$project_root/.build/publish.XXXXXX")
trap 'rm -rf -- "$stage"' EXIT
trap 'exit 1' HUP INT TERM
mkdir "$stage/releases"
# Check the published version before staging. Keep the existing stable pointer.
pull() {
  status=0
  rsync "$@" 2>"$stage/pull.log" || status=$?
  if [ "$status" -eq 23 ] && grep -q 'No such file or directory (2)' "$stage/pull.log"; then
    return 1
  fi
  if [ "$status" -ne 0 ]; then
    cat "$stage/pull.log" >&2
    exit "$status"
  fi
}
case "$version" in ''|*[!0-9A-Za-z.-]*|.|..) echo "invalid release version" >&2; exit 1 ;; esac
if pull -d --list-only "$target/releases/$version/" >/dev/null; then
  echo "release $version is already published" >&2
  exit 1
fi
pull -t "$target/releases/stable.txt" "$stage/releases/stable.txt" || :

"$project_root/Scripts/packaging/package-release.sh" "$version" "$stage" >/dev/null

# The release directory is private while it is staged. Make the site readable.
upload() { rsync -rtp --mkpath --chmod=D755,Fgo-w,Fa+r "$@"; }
upload "$stage/releases/$version/" "$target/releases/$version/"
upload "$stage/install.sh" "$target/"
upload "$stage/releases/stable.txt" "$target/releases/"
echo "published $version to $target; stable is $(cat "$stage/releases/stable.txt")"

#!/bin/sh
# Install the verified shared CLI in SBECTRUM_HOME/bin.
set -eu
umask 077
source_url=https://sbectrum.com
version=
dry_run=
while [ "$#" -gt 0 ]; do
  case "$1" in
    --source) [ "$#" -ge 2 ] || { echo "missing --source value" >&2; exit 1; }; source_url=$2; shift 2 ;;
    --version) [ "$#" -ge 2 ] || { echo "missing --version value" >&2; exit 1; }; version=$2; shift 2 ;;
    --dry-run) dry_run=--dry-run; shift ;;
    *) echo "unknown installer option: $1" >&2; exit 1 ;;
  esac
done
source_url=$(printf '%s' "$source_url" | sed 's:/*$::')
case "$source_url" in
  *[?#@]*|https://|https:///*) echo "invalid release source" >&2; exit 1 ;;
  https://*) ;;
  *) echo "release source must use HTTPS" >&2; exit 1 ;;
esac
home=${SBECTRUM_HOME:-${HOME:?HOME is required}/.sbectrum}
case "$home" in /*) ;; *) echo "SBECTRUM_HOME must be an absolute path" >&2; exit 1 ;; esac
home=$(printf '%s' "$home" | sed 's:/*$::')
[ -n "$home" ] || { echo "installation home must not be the root directory" >&2; exit 1; }
bin="$home/bin"
target="$bin/sbec"
[ ! -L "$home" ] && [ ! -L "$bin" ] || { echo "installation directories must not be symlinks" >&2; exit 1; }
if [ -e "$target" ] || [ -L "$target" ]; then
  echo "sbec already exists at $target; run sbec update or move the old binary before installing" >&2
  exit 1
fi
download() { curl -q --proto '=https' --proto-redir '=https' --max-time 120 --max-redirs 4 -fsSL "$1" -o "$2"; }
case "$(uname -s)" in
  Darwin) os=darwin ;;
  Linux) os=linux ;;
  *) echo "unsupported operating system" >&2; exit 1 ;;
esac
case "$(uname -m)" in
  arm64|aarch64) arch=arm64 ;;
  x86_64|amd64) arch=x64 ;;
  *) echo "unsupported architecture" >&2; exit 1 ;;
esac
if [ "$os" = darwin ] && [ "$arch" = x64 ] && [ "$(/usr/sbin/sysctl -n hw.optional.arm64 2>/dev/null || true)" = 1 ]; then arch=arm64; fi
if [ -n "$dry_run" ]; then
  stage=$(mktemp -d "${TMPDIR:-/tmp}/sbec-install.XXXXXX")
else
  mkdir -p -- "$bin"
  stage=$(mktemp -d "$bin/.sbec-install.XXXXXX")
fi
cleanup() { rm -rf -- "$stage"; }
trap cleanup EXIT
trap 'exit 1' HUP INT TERM
if [ -z "$version" ]; then
  download "$source_url/releases/stable.txt" "$stage/version"
  version=$(cat "$stage/version")
  case "$version" in *-*) echo "invalid stable release version" >&2; exit 1 ;; esac
fi
case "$version" in *[!0-9A-Za-z.-]*|'') echo "invalid release version" >&2; exit 1 ;; esac
printf '%s\n' "$version" | grep -Eq '^v?(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z]+([.-][0-9A-Za-z]+)*)?$' || { echo "invalid release version" >&2; exit 1; }
if [ -n "$dry_run" ]; then
  printf 'Install sbec %s (%s-%s) to %s\n' "$version" "$os" "$arch" "$target"
  exit 0
fi
asset="$source_url/releases/$version/$os-$arch/sbec"
curl -q --proto '=https' --proto-redir '=https' --max-time 120 --max-redirs 4 --max-filesize 67108864 -fsSL "$asset" -o "$stage/sbec"
download "$asset.sha256" "$stage/checksum"
expected=$(cat "$stage/checksum")
case "$expected" in *[!0-9a-f]*|'') echo "invalid release checksum" >&2; exit 1 ;; esac
printf '%s\n' "$expected" | grep -Eq '^[0-9a-f]{64}$' || { echo "invalid release checksum" >&2; exit 1; }
if command -v sha256sum >/dev/null 2>&1; then
  actual=$(sha256sum "$stage/sbec" | cut -d ' ' -f 1)
elif command -v shasum >/dev/null 2>&1; then
  actual=$(shasum -a 256 "$stage/sbec" | cut -d ' ' -f 1)
else
  echo "sha256sum or shasum is required" >&2; exit 1
fi
[ "$actual" = "$expected" ] || { echo "bootstrap checksum mismatch" >&2; exit 1; }
[ -s "$stage/sbec" ] || { echo "release binary is empty" >&2; exit 1; }
chmod 755 "$stage/sbec"
# Link the staged file into place. An existing destination causes failure.
ln -- "$stage/sbec" "$bin"
printf 'Installed sbec %s to %s\n' "$version" "$target"
case ":${PATH:-}:" in
  *":$bin:"*) ;;
  *) printf 'Add %s to PATH to use sbec.\n' "$bin" >&2 ;;
esac

#!/bin/sh
set -eu

dest=${1:-"$HOME/.local/bin"}
case "$dest" in
  /*) ;;
  *) echo "Expected an absolute install directory" >&2; exit 1 ;;
esac

cd "$(dirname "$0")/.."
mkdir -p "$dest"
stage=$(mktemp -d "$dest/.tracks-preview.XXXXXXXX")
trap 'rm -rf "$stage"' EXIT
trap 'exit 1' HUP INT TERM
make build-v4 V4_BIN_DIR="$stage"
for name in tracks-core-v4 tracks-v4; do
  if [ -d "$dest/$name" ]; then
    echo "Cannot replace directory $dest/$name" >&2
    exit 1
  fi
done
for name in tracks-core-v4 tracks-v4; do
  mv -f "$stage/$name" "$dest/$name"
done
echo "Installed preview in $dest. Run $dest/tracks-v4 to open it."

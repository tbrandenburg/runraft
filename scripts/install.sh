#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."
binary="$(pwd -P)/.runraft-cli"
link="${HOME:?}/.local/bin/runraft"

if [[ -L "$link" ]]; then
  if [[ "$(readlink "$link")" != "$binary" ]]; then
    echo "Refusing to replace another symlink at $link" >&2
    exit 1
  fi
elif [[ -e "$link" ]]; then
  echo "Refusing to replace an existing file at $link" >&2
  exit 1
fi

case "$1" in
  install)
    if [[ -L "$binary" || -d "$binary" || ( -e "$binary" && ! -L "$link" ) ]]; then
      echo "Unexpected build destination: $binary" >&2
      exit 1
    fi
    if ! command -v go >/dev/null; then
      echo "Go 1.25+ is required to build runraft but 'go' was not found. Install it from https://go.dev/dl/ and retry task install." >&2
      exit 1
    fi
    go build -o "$binary" .
    mkdir -p "$(dirname "$link")"
    if [[ ! -L "$link" ]]; then
      ln -s "$binary" "$link"
    fi
    echo "Installed $link. Keep this checkout."
    case ":$PATH:" in
      *":$(dirname "$link"):"*) ;;
      *) echo "$(dirname "$link") is not on your PATH. Add it, then restart your shell:" >&2
         echo "  export PATH=\"$(dirname "$link"):\$PATH\"" >&2 ;;
    esac
    ;;
  uninstall)
    if [[ -L "$link" ]]; then
      rm "$link"
      rm -f "$binary"
    fi
    ;;
  *) exit 2 ;;
esac

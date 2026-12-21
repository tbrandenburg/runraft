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

download_release() {
  local origin slugs=() slug tmp
  if ! command -v gh >/dev/null; then
    echo "Neither Go nor the GitHub CLI was found. Install Go 1.25+ (https://go.dev/dl/) or gh (https://cli.github.com), then rerun task install." >&2
    exit 1
  fi
  origin="$(git remote get-url origin 2>/dev/null | sed -E 's#^(https://|ssh://)?(git@)?github\.com[:/]##; s#\.git$##')" || origin=
  [[ $origin =~ ^[^/]+/[^/]+$ ]] && slugs+=("$origin")
  slugs+=(tbrandenburg/runraft)
  tmp="$(mktemp -d)"
  trap 'rm -rf "$tmp"' RETURN
  for slug in "${slugs[@]}"; do
    rm -f "$tmp"/runraft_linux_amd64*
    gh release download --repo "$slug" --pattern 'runraft_linux_amd64*' --dir "$tmp" >/dev/null 2>&1 || continue
    echo "Using release binary from $slug"
    if ! (cd "$tmp" && sha256sum -c runraft_linux_amd64.sha256 >/dev/null); then
      echo "Checksum verification failed for the release binary from $slug; nothing installed." >&2
      exit 1
    fi
    chmod +x "$tmp/runraft_linux_amd64"
    mv "$tmp/runraft_linux_amd64" "$binary.new"
    mv "$binary.new" "$binary"
    return
  done
  echo "No release binary found (tried: ${slugs[*]}); install Go 1.25+ (https://go.dev/dl/) and rerun task install." >&2
  exit 1
}

case "$1" in
  install)
    if [[ -L "$binary" || -d "$binary" || ( -e "$binary" && ! -L "$link" ) ]]; then
      echo "Unexpected build destination: $binary" >&2
      exit 1
    fi
    if command -v go >/dev/null && [[ ${RUNRAFT_INSTALL:-} != release ]]; then
      go build -o "$binary" .
    else
      download_release
    fi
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

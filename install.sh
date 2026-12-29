#!/bin/sh
set -eu

install_skm() {
  case $(uname -s) in
    Darwin) os=darwin ;;
    Linux) os=linux ;;
    *) echo "Unsupported OS" >&2; exit 1 ;;
  esac
  case $(uname -m) in
    aarch64|arm64) arch=arm64 ;;
    x86_64|amd64) arch=amd64 ;;
    *) echo "Unsupported architecture" >&2; exit 1 ;;
  esac
  base=https://github.com/eycjur/skm/releases/latest/download
  archive=skm-$os-$arch.tar.gz
  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"' EXIT
  curl -fsSL "$base/$archive" -o "$tmp/$archive"
  curl -fsSL "$base/checksums.txt" -o "$tmp/checksums.txt"
  (
    cd "$tmp"
    awk -v file="$archive" '$2 == file {print $1 "  " file}' checksums.txt > expected
    test -s expected
    if command -v sha256sum >/dev/null; then sha256sum -c expected; else shasum -a 256 -c expected; fi
    tar xzf "$archive" skm LICENSE THIRD_PARTY_NOTICES
  )
  mkdir -p "$HOME/.local/bin" "$HOME/.local/share/skm"
  install -m 755 "$tmp/skm" "$HOME/.local/bin/skm"
  install -m 644 "$tmp/LICENSE" "$tmp/THIRD_PARTY_NOTICES" "$HOME/.local/share/skm/"
  echo "Installed $HOME/.local/bin/skm"
}
install_skm

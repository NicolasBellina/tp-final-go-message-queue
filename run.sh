#!/bin/sh
set -eu
cd "$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
if command -v go >/dev/null 2>&1; then
  go_bin=$(command -v go)
else
  version=1.27.4
  case "$(uname -s)-$(uname -m)" in
    Darwin-arm64) platform=darwin-arm64; digest=91a44a2b8a716600ad94a4f143e156116620db8828086a6e3602291be9bd0bb4 ;;
    Darwin-x86_64) platform=darwin-amd64; digest=2b799377704ef12db39bd254995d5c348c9cc8d86562ca817724390e56c38f43 ;;
    Linux-x86_64) platform=linux-amd64; digest=7226736c2339719cda28fbf3a54d71aa63bcefe376e98cef00034268dab24840 ;;
    Linux-aarch64|Linux-arm64) platform=linux-arm64; digest=3392582988a273a87ab5043ee1b2c9c17a2c3c00580bf9326c47a2e0aaaeac92 ;;
    *) printf 'Installez Go 1.24 ou plus récent depuis https://go.dev/dl/\n' >&2; exit 1 ;;
  esac
  target=".tools/$version-$platform"
  if [ ! -x "$target/go/bin/go" ]; then
    mkdir -p .tools
    scratch=$(mktemp -d .tools/download.XXXXXX)
    trap 'rm -rf "$scratch"' EXIT HUP INT TERM
    printf 'Téléchargement de Go %s depuis go.dev dans .tools/…\n' "$version"
    curl --fail --location --silent --show-error "https://go.dev/dl/go$version.$platform.tar.gz" -o "$scratch/go.tar.gz"
    if command -v shasum >/dev/null 2>&1; then
      actual=$(shasum -a 256 "$scratch/go.tar.gz" | cut -d ' ' -f 1)
    else
      actual=$(sha256sum "$scratch/go.tar.gz" | cut -d ' ' -f 1)
    fi
    [ "$actual" = "$digest" ] || { printf 'La vérification SHA-256 a échoué.\n' >&2; exit 1; }
    tar -xzf "$scratch/go.tar.gz" -C "$scratch"
    mkdir -p "$target"
    mv "$scratch/go" "$target/go"
    rm -rf "$scratch"
    trap - EXIT HUP INT TERM
  fi
  go_bin="$PWD/$target/go/bin/go"
fi
if [ "${1:-}" = --test ]; then
  "$go_bin" test -race -cover ./...
  "$go_bin" vet ./...
  "$go_bin" build -o /dev/null .
else
  exec "$go_bin" run . "$@"
fi

#!/bin/sh
# Installs commitx-connect: the connector that gives your own Claude Code or Codex the CommitX tools.
#   curl -fsSL https://raw.githubusercontent.com/HelloSandeep29/commitx-connect/main/install.sh | sh
# Puts the binary in ~/.local/bin (or $COMMITX_BIN_DIR) after checking its SHA-256 against the release's SHA256SUMS.
set -eu
repo=HelloSandeep29/commitx-connect
dir=${COMMITX_BIN_DIR:-$HOME/.local/bin}
os=$(uname -s | tr '[:upper:]' '[:lower:]')
case "$os" in linux|darwin) ;; *) echo "Unsupported system $os. On Windows download commitx-connect-windows-amd64.exe from https://github.com/$repo/releases" >&2; exit 1 ;; esac
case "$(uname -m)" in x86_64|amd64) arch=amd64 ;; aarch64|arm64) arch=arm64 ;; *) echo "Unsupported CPU $(uname -m)" >&2; exit 1 ;; esac
name=commitx-connect-$os-$arch
base=${COMMITX_RELEASE_URL:-https://github.com/$repo/releases/latest/download}
tmp=$(mktemp -d)
trap 'rm -r "$tmp"' EXIT
curl -fsSL "$base/$name" -o "$tmp/$name"
curl -fsSL "$base/SHA256SUMS" -o "$tmp/SHA256SUMS"
want=$(grep " $name\$" "$tmp/SHA256SUMS" | cut -d' ' -f1)
if command -v sha256sum >/dev/null 2>&1; then got=$(sha256sum "$tmp/$name" | cut -d' ' -f1); else got=$(shasum -a 256 "$tmp/$name" | cut -d' ' -f1); fi
[ -n "$want" ] && [ "$want" = "$got" ] || { echo "Checksum mismatch: not installing." >&2; exit 1; }
mkdir -p "$dir"
install -m 755 "$tmp/$name" "$dir/commitx-connect"
echo "Installed $dir/commitx-connect"
case ":$PATH:" in *":$dir:"*) ;; *) echo "Add $dir to your PATH to run it by name." ;; esac
echo "Next: commitx-connect login && commitx-connect install"

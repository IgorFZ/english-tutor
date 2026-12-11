#!/usr/bin/env bash
set -euo pipefail
for dependency in curl uname; do
  command -v "$dependency" >/dev/null 2>&1 || { printf 'Missing dependency: %s\n' "$dependency" >&2; exit 1; }
done
case "$(uname -s)" in Linux) os=linux ;; Darwin) os=darwin ;; *) echo 'Unsupported operating system' >&2; exit 1 ;; esac
case "$(uname -m)" in x86_64|amd64) arch=amd64 ;; aarch64|arm64) arch=arm64 ;; *) echo 'Unsupported architecture' >&2; exit 1 ;; esac
if command -v sha256sum >/dev/null 2>&1; then
  verify() { sha256sum -c "$1"; }
elif command -v shasum >/dev/null 2>&1; then
  verify() { shasum -a 256 -c "$1"; }
else
  echo 'A SHA-256 utility (sha256sum or shasum) is required.' >&2; exit 1
fi
tmpdir=$(mktemp -d "${TMPDIR:-/tmp}/english-tutor.XXXXXXXX")
trap 'rm -rf -- "$tmpdir"' EXIT
asset="english-tutor-${os}-${arch}"
release_url=${ENGLISH_TUTOR_RELEASE_URL:-https://github.com/IgorFZ/english-tutor/releases/latest/download}
curl -fsSL "$release_url/$asset" -o "$tmpdir/$asset"
curl -fsSL "$release_url/$asset.sha256" -o "$tmpdir/$asset.sha256"
(cd "$tmpdir" && verify "$asset.sha256")
chmod +x "$tmpdir/$asset"
"$tmpdir/$asset" install "$@"
printf '\nRun english-tutor settings. Restart your coding agents.\n'
printf 'Tip: pass install options through, e.g. bash install.sh --agent opencode,claude or --list.\n'
printf 'If the command is not found, add ~/.local/bin to your PATH.\n'

#!/usr/bin/env bash
set -euo pipefail

for dependency in curl tar python3; do
  if ! command -v "$dependency" >/dev/null 2>&1; then
    printf 'English Tutor requires %s. Install it and try again.\n' "$dependency" >&2
    exit 1
  fi
done

temp_dir=$(mktemp -d "${TMPDIR:-/tmp}/english-tutor.XXXXXXXX")
trap 'rm -rf -- "$temp_dir"' EXIT
archive_url=${ENGLISH_TUTOR_ARCHIVE_URL:-https://github.com/IgorFZ/english-tutor/archive/refs/heads/main.tar.gz}
curl -fsSL "$archive_url" -o "$temp_dir/source.tar.gz"
mkdir "$temp_dir/source"
tar -xzf "$temp_dir/source.tar.gz" -C "$temp_dir/source"
source_dir="$temp_dir/source/english-tutor-main"
if [ ! -f "$source_dir/install-global.py" ]; then
  printf 'Downloaded archive has an unexpected layout.\n' >&2
  exit 1
fi
python3 "$source_dir/install-global.py"
printf '\nRun english-tutor settings to get started. Restart your coding agents.\n'
printf 'If the command is not found, add ~/.local/bin to your PATH.\n'

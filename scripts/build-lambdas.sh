#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
output_dir="${LAMBDA_OUTPUT_DIR:-$repo_root/dist}"
mkdir -p "$output_dir"

for command_dir in "$repo_root"/cmd/*; do
  [[ -d "$command_dir" ]] || continue
  name="$(basename "$command_dir")"
  temp_dir="$(mktemp -d "$output_dir/.${name}.XXXXXX")"
  trap 'rm -rf "$temp_dir"' EXIT

  echo "Building cmd/$name for linux/arm64"
  (
    cd "$repo_root"
    GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -tags lambda.norpc -trimpath -ldflags='-s -w' -o "$temp_dir/bootstrap" "./cmd/$name"
  )
  (
    cd "$temp_dir"
    zip -q -X "$output_dir/$name.zip" bootstrap
  )
  rm -rf "$temp_dir"
  trap - EXIT
done

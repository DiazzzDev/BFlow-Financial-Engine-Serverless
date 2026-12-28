#!/usr/bin/env bash
set -euo pipefail

warn_at=250
fail_at=300
failed=0

while IFS= read -r file; do
  lines=$(wc -l < "$file")
  if (( lines > fail_at )); then
    printf 'FAIL %s: %d lines (limit %d)\n' "$file" "$lines" "$fail_at"
    failed=1
  elif (( lines > warn_at )); then
    printf 'WARN %s: %d lines (warning threshold %d)\n' "$file" "$lines" "$warn_at"
  fi
done < <(find . -type f -name '*.go' ! -name '*_test.go')

exit "$failed"

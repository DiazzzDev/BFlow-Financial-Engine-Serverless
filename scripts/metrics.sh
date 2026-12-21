#!/usr/bin/env bash
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

mapfile -d '' production_files < <(
  find . -type f -name '*.go' ! -name '*_test.go' \
    ! -path './vendor/*' ! -path './dist/*' -print0
)

printf '%s\n' 'Top 15 production Go files by lines:'
for file in "${production_files[@]}"; do
  printf '%s\t%s\n' "$(wc -l < "$file")" "$file"
done | sort -k1,1nr | awk 'NR <= 15 { printf "%5d %s\n", $1, $2 }'

printf '\n%s\n' 'Top 15 production Go functions by lines:'
for file in "${production_files[@]}"; do
  awk -v file="$file" '
    function emit() {
      printf "%d\t%s:%d\t%s\n", func_lines, file, start, signature
    }
    /^func[[:space:]]/ {
      active = 1
      start = NR
      func_lines = 0
      signature = $0
    }
    active {
      func_lines++
      if ($0 ~ /^}$/) {
        emit()
        active = 0
      }
    }
    END {
      if (active) emit()
    }
  ' "$file"
done | sort -k1,1nr | awk '
  NR <= 15 {
    signature = substr($0, index($0, $3))
    printf "%5d %s %s\n", $1, $2, signature
  }
'

test_files=()
while IFS= read -r -d '' file; do
  test_files+=("$file")
done < <(find . -type f -name '*_test.go' ! -path './vendor/*' -print0)

test_count="$(
  grep -hE '^func (Test|Benchmark|Example)' "${test_files[@]}" |
    wc -l | tr -d ' '
)"
printf '\nTest files: %d\n' "${#test_files[@]}"
printf 'Test/benchmark/example functions: %s\n' "$test_count"
parity_count="$(
  awk '/^[[:space:]]*\{name:/ { count++ } END { print count+0 }' \
    internal/parity/read_api_integration_test.go
)"
printf 'Declared read API parity cases: %s\n' "$parity_count"

printf '\n%s\n' 'Lambda ZIP sizes:'
for domain in dashboard wallets transactions budgets categories notifications subscription-webhooks; do
  archive="dist/${domain}.zip"
  if [[ -f "$archive" ]]; then
    printf '%-24s %s bytes\n' "$archive" "$(wc -c < "$archive" | tr -d ' ')"
  else
    printf '%-24s %s\n' "$archive" 'not built'
  fi
done

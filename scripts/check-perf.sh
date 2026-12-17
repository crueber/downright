#!/usr/bin/env bash
# Runs the 500 KB Markdown benchmark and fails if ns/op exceeds the budget (default 50 ms).
# Shared CI runners may override DOWNRIGHT_PERF_BUDGET_MS per AGENTS.md Invariant #11.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

budget_ms="${DOWNRIGHT_PERF_BUDGET_MS:-50}"
if ! [[ "$budget_ms" =~ ^[1-9][0-9]*$ ]]; then
  echo "FAIL: DOWNRIGHT_PERF_BUDGET_MS must be a positive integer (got '$budget_ms')" >&2
  exit 2
fi
budget_ns=$((budget_ms * 1000000))

out="$(mktemp "${TMPDIR:-/tmp}/downright-perf.XXXXXX")"
trap 'rm -f "$out"' EXIT

echo "==> go test -run '^$' -bench '^BenchmarkRender500KB\$' -benchmem -count=5 ./internal/markdown"
go test -run '^$' -bench '^BenchmarkRender500KB$' -benchmem -count=5 ./internal/markdown | tee "$out"

lines=()
while IFS= read -r line; do
  [ -n "$line" ] && lines+=("$line")
done < <(grep -E '^BenchmarkRender500KB(-[0-9]+)?[[:space:]]' "$out" || true)

if [ "${#lines[@]}" -eq 0 ]; then
  echo "FAIL: BenchmarkRender500KB result line not found in go test output" >&2
  exit 1
fi

ns_op=""
for line in "${lines[@]}"; do
  sample="$(awk '{for (i = 1; i <= NF; i++) if ($i == "ns/op") {print $(i - 1); exit}}' <<<"$line")"
  if [ -z "$sample" ] || ! awk -v v="$sample" 'BEGIN { exit !(v ~ /^[0-9]+(\.[0-9]+)?$/) }'; then
    echo "FAIL: could not parse ns/op from benchmark line: $line" >&2
    exit 1
  fi
  if [ -z "$ns_op" ] || awk -v a="$sample" -v b="$ns_op" 'BEGIN { exit !(a < b) }'; then
    ns_op="$sample"
  fi
done

ms_op="$(awk -v ns="$ns_op" 'BEGIN { printf "%.2f", ns / 1000000 }')"
echo "BenchmarkRender500KB: best of ${#lines[@]} = ${ns_op} ns/op (${ms_op} ms/op), budget < ${budget_ms} ms/op"

if awk -v ns="$ns_op" -v budget="$budget_ns" 'BEGIN { exit !(ns >= budget) }'; then
  echo "FAIL: 500 KB Markdown render budget exceeded: best of ${#lines[@]} = ${ms_op} ms/op >= ${budget_ms} ms/op (${ns_op} ns/op >= ${budget_ns} ns/op)" >&2
  exit 1
fi
echo "perf-check: ok"

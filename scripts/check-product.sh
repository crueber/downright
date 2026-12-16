#!/usr/bin/env bash
# Verifies PRODUCT-CHECKLIST.md completeness, zero secret leaks, zero CDN templates, and site/ checks.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

status=0
fail() { echo "FAIL: $*" >&2; status=1; }

if [ ! -s PRODUCT-CHECKLIST.md ]; then
  fail "PRODUCT-CHECKLIST.md is missing or empty"
else
  grep -q "^## Answers" PRODUCT-CHECKLIST.md || fail "PRODUCT-CHECKLIST.md missing ## Answers"
  grep -q "^## Launch gate" PRODUCT-CHECKLIST.md || fail "PRODUCT-CHECKLIST.md missing ## Launch gate"
  for n in $(seq 1 20); do
    grep -qE "^${n}\. \[" PRODUCT-CHECKLIST.md || fail "PRODUCT-CHECKLIST.md missing item ${n}"
  done
fi

if [ -f .env.example ]; then
  if grep -qE '^DOWNRIGHT_UPDATE_PRIVKEY_HEX=($|replace-with-)' .env.example; then
    :
  else
    fail ".env.example should keep DOWNRIGHT_UPDATE_PRIVKEY_HEX empty or a placeholder"
  fi
fi

if ! bash scripts/site-check.sh; then
  status=1
fi

if [ "$status" -eq 0 ]; then
  echo "product-check: ok"
fi
exit "$status"

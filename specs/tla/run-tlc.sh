#!/usr/bin/env bash
# Exhaustively model-check every TLA+ configuration with TLC.
# Buggy configs are expected to violate their invariant; fixed configs must pass.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
TLA_JAR="${TLA_JAR:-/tmp/tla/tla2tools.jar}"
if [ ! -f "$TLA_JAR" ]; then
  echo "TLA+ tools not found at $TLA_JAR" >&2
  echo "Download: curl -fsSL -o /tmp/tla/tla2tools.jar https://github.com/tlaplus/tlaplus/releases/latest/download/tla2tools.jar" >&2
  exit 2
fi

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"; rm -f "$ROOT"/specs/tla/*_TTrace_*' EXIT
failed=0
printf '%-42s %-10s %-10s %s\n' "CONFIG" "EXPECTED" "ACTUAL" "DETAIL"

for cfg in "$ROOT"/specs/tla/*.cfg; do
  base="$(basename "$cfg" .cfg)"
  module="${base%%_*}"
  log="$TMP/$base.log"
  java -cp "$TLA_JAR" tlc2.TLC -metadir "$TMP/$base-meta" -config "$cfg" "$ROOT/specs/tla/${module}.tla" >"$log" 2>&1 || true
  if grep -q 'Invariant .* is violated' "$log"; then
    actual="VIOLATED"
  elif grep -q 'No error has been found' "$log"; then
    actual="PASS"
  else
    actual="ERROR"
  fi
  case "$base" in
    *_buggy|*_crash|*_duplicate) expected="VIOLATED" ;;
    *) expected="PASS" ;;
  esac
  detail="$(grep -E 'Invariant .* is violated|No error has been found|states generated|Error:' "$log" | head -n 1)"
  if [ "$actual" != "$expected" ]; then
    failed=1
    detail="$detail (UNEXPECTED)"
  fi
  printf '%-42s %-10s %-10s %s\n' "$base" "$expected" "$actual" "$detail"
done

exit "$failed"

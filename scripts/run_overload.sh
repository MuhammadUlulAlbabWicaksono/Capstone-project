#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd -- "$SCRIPT_DIR/.." && pwd)"
cd "$ROOT_DIR"

run_k6() {
  if command -v k6 >/dev/null 2>&1; then
    k6 "$@"
    return
  fi

  if command -v docker >/dev/null 2>&1; then
    docker run --rm --network host -i \
      --user "$(id -u):$(id -g)" \
      -v "$ROOT_DIR:/work" \
      -w /work \
      grafana/k6:0.49.0 "$@"
    return
  fi

  echo "Error: k6 tidak ditemukan. Install k6 atau Docker." >&2
  exit 1
}

BASE_URL="${BASE_URL:-http://localhost:8081}"
RATE="${RATE:-900}"
OUT_DIR="${OUT_DIR:-reports}"
mkdir -p "$OUT_DIR"

run_k6 run \
  -e BASE_URL="$BASE_URL" \
  -e RATE="$RATE" \
  --summary-export "$OUT_DIR/overload-summary.json" \
  loadtest/overload.js

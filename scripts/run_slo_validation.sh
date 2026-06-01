#!/usr/bin/env bash
# run_slo_validation.sh — Jalankan SLO validation test
# Usage: ./scripts/run_slo_validation.sh [BASE_URL]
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
OUT_DIR="${OUT_DIR:-reports}"
mkdir -p "$OUT_DIR"

echo "========================================="
echo " SLO Validation Test"
echo " Target : $BASE_URL"
echo " Output : $OUT_DIR/slo-validation-summary.json"
echo "========================================="

set +e
run_k6 run \
  -e BASE_URL="$BASE_URL" \
  --summary-export "$OUT_DIR/slo-validation-summary.json" \
  loadtest/slo_validation.js

EXIT_CODE=$?
set -e

if [ $EXIT_CODE -eq 0 ]; then
  echo ""
  echo "✅ Semua SLO threshold PASSED"
else
  echo ""
  echo "❌ Satu atau lebih SLO threshold FAILED — cek output di atas"
fi

exit $EXIT_CODE

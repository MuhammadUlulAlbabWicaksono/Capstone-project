# Load Test Guide

## Scripts
- `baseline.js`: profil baseline service (`http://localhost:18080`)
- `optimized.js`: profil optimized service (`http://localhost:8081`)
- `overload.js`: validasi proteksi overload (429/503 terkontrol)

## Run Examples

```bash
k6 run -e BASE_URL=http://localhost:18080 --summary-export reports/baseline-summary.json loadtest/baseline.js
k6 run -e BASE_URL=http://localhost:8081 --summary-export reports/optimized-summary.json loadtest/optimized.js
k6 run -e BASE_URL=http://localhost:8081 -e RATE=900 --summary-export reports/overload-summary.json loadtest/overload.js
```

## Metrics utama yang dipakai laporan
- `http_req_duration` -> p50/p95/p99
- `http_reqs` -> throughput (TPS/RPS)
- `http_req_failed` -> error rate
- custom trend per endpoint (`tx_create_duration`, `tx_inquiry_duration`, `balance_inquiry_duration`)

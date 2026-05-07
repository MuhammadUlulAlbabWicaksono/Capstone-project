# Bank Rendra: Peak Load Management Prototype

Prototype ini disusun untuk topik **B.4: Exploding User Data Scalabilities**.

Fokus implementasi adalah membandingkan arsitektur **baseline** dan **optimized** pada beban tinggi, lalu mengevaluasi dampaknya terhadap latency, error rate, dan stabilitas layanan.

## 1. Tujuan Proyek

1. Menjaga layanan tetap berjalan saat simulasi peak load.
2. Menurunkan latency (khususnya p95) dibanding baseline.
3. Menerapkan mekanisme proteksi beban ekstrem.
4. Menerapkan strategi skalabilitas read/write.
5. Menyediakan observability dan capacity planning berbasis SLO.

## 2. Ruang Lingkup Implementasi

### Endpoint yang diuji

| Method | Endpoint | Jenis Beban | Keterangan |
|---|---|---|---|
| POST | `/transactions` | Write-heavy | Create transaction |
| GET | `/transactions/:id` | Read-heavy | Transaction inquiry |
| GET | `/users/:id/balance` | Read-heavy | Balance inquiry |

### Komponen utama

| Komponen | Baseline | Optimized |
|---|---|---|
| Go API service | Ya | Ya |
| PostgreSQL | Ya | Ya |
| Redis cache | Tidak | Ya |
| RabbitMQ queue + worker async | Tidak | Ya |
| Rate limiting | Tidak | Ya |
| Circuit breaker | Tidak | Ya |
| Timeout + retry | Minimal | Ya |
| Backpressure (queue depth threshold) | Tidak | Ya |
| Prometheus + Grafana | Ya | Ya |

## 3. Arsitektur Singkat

```text
Client/k6
  -> API Baseline (direct read/write DB)
  -> API Optimized
      -> Read path: Redis cache -> DB read pool
      -> Write path: enqueue RabbitMQ -> worker async -> DB write pool

Prometheus scrape metrics dari API/worker
Grafana menampilkan dashboard performa
```

## 4. Prasyarat

- Docker dan Docker Compose
- `curl` untuk health check
- Opsional: `k6` native (jika tidak ada, script otomatis fallback ke Docker `grafana/k6`)
- Salin konfigurasi environment:

```bash
cp .env.example .env
```

## 5. Menjalankan Sistem

### Start semua service

```bash
docker compose up -d --build
```

### Verifikasi health

```bash
curl http://localhost:18080/health
curl http://localhost:8081/health
```

Kedua endpoint harus mengembalikan HTTP `200`.

### Port service

- Baseline API: `http://localhost:18080`
- Optimized API: `http://localhost:8081`
- Worker metrics: `http://localhost:9091`
- Prometheus: `http://localhost:9090`
- Grafana: `http://localhost:3000` (`admin/admin`)
- RabbitMQ UI: `http://localhost:15672` (`bankmq/bankmq`)
- PostgreSQL (host): `localhost:5433`

Catatan:
- baseline diekspos di port `18080` untuk menghindari bentrok umum pada `8080`.
- default compose mengikat port ke `127.0.0.1` (localhost only) untuk mengurangi risiko ekspos tidak sengaja.

## 6. Contoh Request API

### Create transaction (optimized)

```bash
curl -X POST http://localhost:8081/transactions \
  -H 'Content-Type: application/json' \
  -d '{"user_id": 1001, "amount": 25000}'
```

### Transaction inquiry

```bash
curl http://localhost:8081/transactions/<transaction_id>
```

### Balance inquiry

```bash
curl http://localhost:8081/users/1001/balance
```

## 7. Menjalankan Load Test

### Baseline

```bash
./scripts/run_baseline.sh
```

Output: `reports/baseline-summary.json`

### Optimized

```bash
./scripts/run_optimized.sh
```

Output: `reports/optimized-summary.json`

### Overload protection test

```bash
./scripts/run_overload.sh
```

Output: `reports/overload-summary.json`

Catatan:
- Skenario `baseline` dan `optimized` diset sekitar 10 menit.
- Jika ingin menghentikan lebih cepat, tekan `Ctrl+C` sekali (k6 tetap menampilkan summary).

## 8. Analisis Hasil

### Bandingkan baseline vs optimized

```bash
./scripts/compare_results.py \
  --baseline reports/baseline-summary.json \
  --optimized reports/optimized-summary.json
```

### Capacity planning berbasis SLO

```bash
./scripts/capacity_plan.py \
  --summary reports/optimized-summary.json \
  --target-rps 500 \
  --current-instances 1 \
  --instance-hourly-cost 0.12 \
  --safety-factor 1.3 \
  --slo-p95-ms 1000 \
  --slo-error-rate 0.01
```

## 9. Observability

- Dashboard Grafana sudah diprovision otomatis.
- Buka `http://localhost:3000`, lalu masuk ke folder **Capstone**.
- Dashboard utama: **Bank Peak Load Management**.
- Prometheus alert rules tersedia untuk:
  - p95 latency tinggi
  - 5xx error rate tinggi
  - queue depth mendekati threshold backpressure

## 10. Dataset

Seed default saat container PostgreSQL pertama kali dibuat:

- `50.000` user
- `250.000` transaction dummy

Untuk menambah ~`1.000.000` transaction (opsional):

```bash
docker compose exec postgres \
  psql -U bank -d bankdb \
  -f /docker-entrypoint-initdb.d/003_seed_large_optional.sql
```

## 11. Troubleshooting

### A. `failed to bind host port ... address already in use`

Ada port yang sedang dipakai proses lain.

Cek port yang bentrok:

```bash
ss -ltnp | rg ':18080|:8081|:5433|:6379|:5672|:15672|:3000|:9090|:9091'
```

Lalu stop proses yang memakai port tersebut, atau ubah mapping port di `docker-compose.yml`.

### B. `k6: command not found`

Ini bukan karena shell (`fish`/`bash`), melainkan binary `k6` belum ada di `PATH`.

Pilihan solusi:

1. Pakai script bawaan project (`run_baseline.sh`, `run_optimized.sh`, `run_overload.sh`), karena sudah fallback otomatis ke Docker image `grafana/k6`.
2. Install `k6` native (Arch/CachyOS):

```bash
sudo pacman -S k6
# atau
yay -S k6-bin
```

### C. `failed to handle the end-of-test summary ... permission denied`

Biasanya terjadi karena file `reports/*.json` pernah dibuat user lain (mis. root) dari run lama.

Perbaikan:

```bash
mkdir -p reports
sudo chown -R "$USER:$USER" reports
```

Catatan: script terbaru sudah menjalankan container k6 dengan UID/GID user aktif agar kasus ini tidak berulang.

### D. Output k6 terlihat lama (mis. `00m50s/10m00s`)

Itu normal. Skenario baseline/optimized memang diset sekitar 10 menit agar metrik stabil.

Jika ingin selesai lebih cepat, tekan `Ctrl+C` sekali. k6 tetap menampilkan summary akhir.

### E. Docker pull/build timeout (`TLS handshake timeout`, `connection reset`)

Biasanya gangguan jaringan saat pull image dari Docker Hub.

Coba ulang:

```bash
docker compose pull
docker compose up -d --build
```

## 12. Struktur Direktori

```text
cmd/
  api/
  worker/
internal/
  cache/ config/ httpapi/ logger/ metrics/
  middleware/ model/ protection/ queue/
  repository/ requestctx/ service/
loadtest/
migrations/
prometheus/
grafana/
scripts/
```

## 13. Operasional Harian

```bash
# lihat status service
docker compose ps

# lihat log
docker compose logs -f --tail=200

# stop semua service
docker compose down
```

## 14. Catatan Keamanan

Konfigurasi di repository ini menggunakan **credential demo** untuk kebutuhan akademik/lokal.

Sebelum repo dijadikan public, lakukan minimal:

1. Ganti semua credential demo di `.env` (`DB_PASSWORD`, `REDIS_PASSWORD`, `RABBITMQ_PASS`, `GRAFANA_ADMIN_PASSWORD`).
2. Tetap gunakan `HOST_BIND=127.0.0.1` untuk development lokal.
3. Jangan commit file `.env` yang berisi credential aktual.
4. Jika deploy ke server, gunakan secret manager/CI secret dan nonaktifkan port yang tidak perlu diekspos.

Lihat juga dokumen ringkas keamanan di [SECURITY.md](/home/ndra/capstone-project/SECURITY.md).

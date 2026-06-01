/**
 * SLO Validation Test — bank-rendra
 *
 * Memvalidasi semua baris SLO yang didefinisikan:
 *   - Throughput    : 250–500 RPS stabil
 *   - Latency Read  : p95 <= 1000ms  (balance & tx inquiry)
 *   - Latency Write : p95 <= 2000ms  (create transaction)
 *   - Reliability   : error rate peak < 1%, sum <= 2%
 *   - Availability  : 0% crash — sistem TIDAK boleh return uncontrolled 5xx
 *
 * Cara run:
 *   k6 run -e BASE_URL=http://localhost:8081 loadtest/slo_validation.js
 */

import http from 'k6/http';
import { check, sleep } from 'k6';
import { Counter, Rate, Trend } from 'k6/metrics';

const BASE_URL = __ENV.BASE_URL || 'http://localhost:8081';

// ---------- Custom Metrics ----------
const readLatency    = new Trend('slo_read_latency_ms',  true); // balance + inquiry
const writeLatency   = new Trend('slo_write_latency_ms', true); // create transaction
const errorRateTop   = new Rate('slo_error_rate_top');          // HTTP 5xx di peak load
const uncontrolled5xx = new Counter('slo_uncontrolled_5xx');    // 5xx bukan 429/503

// ---------- Skenario ----------
// Phase 1 (ramp-up)  : naik ke 250 RPS  → steady 2 menit
// Phase 2 (peak)     : naik ke 500 RPS  → steady 3 menit  ← validasi SLO reliability
// Phase 3 (ramp-down): turun ke 0
export const options = {
  scenarios: {
    slo_rampup: {
      executor: 'ramping-arrival-rate',
      startRate: 50,
      timeUnit: '1s',
      preAllocatedVUs: 150,
      maxVUs: 600,
      stages: [
        { duration: '1m', target: 250 }, // ramp ke 250 RPS
        { duration: '2m', target: 250 }, // steady – throughput SLO bawah
        { duration: '1m', target: 500 }, // ramp ke 500 RPS
        { duration: '3m', target: 500 }, // steady peak – validasi reliability & latency
        { duration: '1m', target: 0   }, // ramp down
      ],
    },
  },

  // ============================================================
  // THRESHOLDS — pemetaan langsung ke tabel SLO
  // ============================================================
  thresholds: {
    // Latency Read  p95 <= 1000ms
    'slo_read_latency_ms': ['p(95)<1000'],

    // Latency Write p95 <= 2000ms
    'slo_write_latency_ms': ['p(95)<2000'],

    // Error Rate (Top / peak)  < 1%
    // Diukur dari seluruh tes, proxy untuk perilaku saat peak
    'slo_error_rate_top': ['rate<0.01'],

    // Error Rate (Sum / keseluruhan)  <= 2%
    'http_req_failed': ['rate<0.02'],

    // Availability: 0 uncontrolled 5xx (bukan 429/503)
    'slo_uncontrolled_5xx': ['count<1'],
  },
};

// 429 & 503 adalah terkontrol (rate limit / backpressure) → BUKAN failure
http.setResponseCallback(
  http.expectedStatuses({ min: 200, max: 299 }, 404, 429, 503)
);

function randUserId()  { return Math.floor(Math.random() * 50000) + 1; }
function randAmount()  { return Math.floor(Math.random() * 250000) + 5000; }

export default function () {
  const userId = randUserId();

  // --- READ: balance inquiry (p95 <= 1000ms) ---
  const balRes = http.get(`${BASE_URL}/users/${userId}/balance`);
  readLatency.add(balRes.timings.duration);

  const balOk = check(balRes, {
    '[READ] balance: status expected': (r) => [200, 429, 503].includes(r.status),
  });

  // 5xx yang bukan 429/503 = uncontrolled crash
  if (balRes.status >= 500 && balRes.status !== 503) {
    uncontrolled5xx.add(1);
    errorRateTop.add(1);
  } else {
    errorRateTop.add(!balOk ? 1 : 0);
  }

  // --- WRITE: create transaction (p95 <= 2000ms) — 40% traffic ---
  if (Math.random() < 0.40) {
    const payload = JSON.stringify({ user_id: userId, amount: randAmount() });
    const params  = { headers: { 'Content-Type': 'application/json' } };

    const createRes = http.post(`${BASE_URL}/transactions`, payload, params);
    writeLatency.add(createRes.timings.duration);

    const createOk = check(createRes, {
      '[WRITE] create tx: status expected': (r) => [201, 202, 429, 503].includes(r.status),
    });

    if (createRes.status >= 500 && createRes.status !== 503) {
      uncontrolled5xx.add(1);
      errorRateTop.add(1);
    } else {
      errorRateTop.add(!createOk ? 1 : 0);
    }

    // --- READ: transaction inquiry (p95 <= 1000ms) ---
    if (createRes.status === 201 || createRes.status === 202) {
      const body = createRes.json();
      if (body && body.transaction_id) {
        const inqRes = http.get(`${BASE_URL}/transactions/${body.transaction_id}`);
        readLatency.add(inqRes.timings.duration);

        check(inqRes, {
          '[READ] inquiry: status expected': (r) => [200, 404, 429, 503].includes(r.status),
        });

        if (inqRes.status >= 500 && inqRes.status !== 503) {
          uncontrolled5xx.add(1);
        }
      }
    }
  }

  sleep(Math.random() * 0.3 + 0.05);
}

// ---------- Summary kustom saat selesai ----------
export function handleSummary(data) {
  function get(metric, field) {
    var m = data.metrics[metric];
    if (!m || !m.values) { return null; }
    return m.values[field] !== undefined ? m.values[field] : null;
  }

  var p95ReadRaw  = get('slo_read_latency_ms',  'p(95)');
  var p95WriteRaw = get('slo_write_latency_ms', 'p(95)');
  var p95Read     = p95ReadRaw  !== null ? p95ReadRaw  : 'N/A';
  var p95Write    = p95WriteRaw !== null ? p95WriteRaw : 'N/A';
  var errTop      = (((get('slo_error_rate_top', 'rate') || 0)) * 100).toFixed(2);
  var errSum      = (((get('http_req_failed',    'rate') || 0)) * 100).toFixed(2);
  var crash5xx    = get('slo_uncontrolled_5xx', 'count') || 0;
  var rpsRaw      = get('http_reqs', 'rate');
  var rps         = rpsRaw !== null ? rpsRaw.toFixed(1) : 'N/A';

  function pass(val, target, lte) {
    if (lte === undefined) { lte = true; }
    var ok = lte ? val <= target : val >= target;
    return ok ? 'PASS' : 'FAIL';
  }

  function fmt(val) {
    return val !== 'N/A' && val.toFixed ? val.toFixed(0) : String(val);
  }

  const report = `
╔══════════════════════════════════════════════════════════╗
║              SLO VALIDATION REPORT — bank-rendra         ║
╠══════════════════════════════════════════════════════════╣
║  Kategori     │ Metrik           │ Target   │ Aktual     ║
╠══════════════════════════════════════════════════════════╣
║  Throughput   │ RPS aktual       │ 250–500  │ ${String(rps).padEnd(8)} ${Number(rps) >= 250 && Number(rps) <= 500 ? '✅ PASS' : (Number(rps) > 500 ? '⚠ OVER' : '❌ LOW')}  ║
║  Latency      │ p95 Read (ms)    │ <=1000   │ ${String(fmt(p95Read)).padEnd(8)} ${p95Read !== 'N/A' ? pass(p95Read, 1000) : 'N/A'}  ║
║  Latency      │ p95 Write (ms)   │ <=2000   │ ${String(fmt(p95Write)).padEnd(8)} ${p95Write !== 'N/A' ? pass(p95Write, 2000) : 'N/A'}  ║
║  Reliability  │ Error Rate Top % │ <1%      │ ${String(errTop+'%').padEnd(8)} ${pass(parseFloat(errTop), 1)}  ║
║  Reliability  │ Error Rate Sum % │ <=2%     │ ${String(errSum+'%').padEnd(8)} ${pass(parseFloat(errSum), 2)}  ║
║  Availability │ Uncontrolled 5xx │ 0        │ ${String(crash5xx).padEnd(8)} ${crash5xx === 0 ? '✅ PASS' : '❌ FAIL'}  ║
╚══════════════════════════════════════════════════════════╝
`;

  console.log(report);

  return {
    stdout: report,
    'reports/slo-validation-summary.json': JSON.stringify(data, null, 2),
  };
}

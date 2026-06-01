import http from 'k6/http';
import { check, sleep } from 'k6';
import { Counter, Trend } from 'k6/metrics';

const BASE_URL = __ENV.BASE_URL || 'http://localhost:18080';

const txCreateTrend = new Trend('tx_create_duration', true);
const txInquiryTrend = new Trend('tx_inquiry_duration', true);
const balanceTrend = new Trend('balance_inquiry_duration', true);
const businessErrors = new Counter('business_errors');

export const options = {
  scenarios: {
    mixed: {
      executor: 'ramping-vus',
      stages: [
        { duration: '2m', target: 80 },
        { duration: '4m', target: 180 },
        { duration: '2m', target: 300 },
        { duration: '2m', target: 0 }
      ]
    }
  },
  // Thresholds disesuaikan dengan SLO baseline (mode tanpa optimasi).
  // Nilai lebih longgar dari SLO optimized karena ini mode tanpa cache/worker.
  thresholds: {
    http_req_failed:          ['rate<0.05'],   // toleransi lebih longgar untuk baseline
    http_req_duration:        ['p(95)<3000'],  // overall
    tx_create_duration:       ['p(95)<3000'],  // Write baseline — belum async worker
    tx_inquiry_duration:      ['p(95)<1500'],  // Read baseline
    balance_inquiry_duration: ['p(95)<1500'],  // Read baseline
  }
};

function randomUserId() {
  return Math.floor(Math.random() * 50000) + 1;
}

function randomAmount() {
  return Math.floor(Math.random() * 250000) + 5000;
}

export default function () {
  const userId = randomUserId();

  const balanceRes = http.get(`${BASE_URL}/users/${userId}/balance`);
  balanceTrend.add(balanceRes.timings.duration);
  if (!check(balanceRes, { 'balance status 200': (r) => r.status === 200 })) {
    businessErrors.add(1);
  }

  if (Math.random() < 0.35) {
    const payload = JSON.stringify({ user_id: userId, amount: randomAmount() });
    const params = { headers: { 'Content-Type': 'application/json' } };

    const createRes = http.post(`${BASE_URL}/transactions`, payload, params);
    txCreateTrend.add(createRes.timings.duration);

    const createOk = check(createRes, {
      'create status 201 or 202': (r) => r.status === 201 || r.status === 202
    });

    if (!createOk) {
      businessErrors.add(1);
    } else {
      const body = createRes.json();
      if (body && body.transaction_id) {
        const inquiryRes = http.get(`${BASE_URL}/transactions/${body.transaction_id}`);
        txInquiryTrend.add(inquiryRes.timings.duration);

        if (!check(inquiryRes, { 'inquiry status valid': (r) => [200, 404].includes(r.status) })) {
          businessErrors.add(1);
        }
      }
    }
  }

  sleep(Math.random() * 0.6 + 0.1);
}

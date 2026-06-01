import http from 'k6/http';
import { check, sleep } from 'k6';
import { Counter, Trend } from 'k6/metrics';

const BASE_URL = __ENV.BASE_URL || 'http://localhost:8081';

const txCreateTrend = new Trend('tx_create_duration', true);
const txInquiryTrend = new Trend('tx_inquiry_duration', true);
const balanceTrend = new Trend('balance_inquiry_duration', true);
const protectedRejections = new Counter('protected_rejections');
const businessErrors = new Counter('business_errors');

export const options = {
  scenarios: {
    mixed: {
      executor: 'ramping-vus',
      stages: [
        { duration: '2m', target: 120 },
        { duration: '4m', target: 260 },
        { duration: '2m', target: 400 },
        { duration: '2m', target: 0 }
      ]
    }
  },
  // Thresholds sesuai SLO:
  //   Latency Read  p95 <= 1000ms  (balance & tx inquiry)
  //   Latency Write p95 <= 2000ms  (create transaction)
  //   Error Rate Top < 1%, Error Rate Sum <= 2%
  thresholds: {
    http_req_failed:          ['rate<0.02'],   // SLO: Error Rate Sum <= 2%
    http_req_duration:        ['p(95)<1500'],  // overall ketat
    tx_create_duration:       ['p(95)<2000'],  // SLO: p95 Write <= 2000ms
    tx_inquiry_duration:      ['p(95)<1000'],  // SLO: p95 Read <= 1000ms
    balance_inquiry_duration: ['p(95)<1000'],  // SLO: p95 Read <= 1000ms
  }
};

http.setResponseCallback(
  http.expectedStatuses({ min: 200, max: 299 }, 404, 429, 503)
);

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
  const balanceOk = check(balanceRes, {
    'balance status expected': (r) => [200, 429, 503].includes(r.status)
  });
  if (balanceRes.status === 429 || balanceRes.status === 503) {
    protectedRejections.add(1);
  } else if (!balanceOk) {
    businessErrors.add(1);
  }

  if (Math.random() < 0.4) {
    const payload = JSON.stringify({ user_id: userId, amount: randomAmount() });
    const params = { headers: { 'Content-Type': 'application/json' } };

    const createRes = http.post(`${BASE_URL}/transactions`, payload, params);
    txCreateTrend.add(createRes.timings.duration);

    const createOk = check(createRes, {
      'create status expected': (r) => [201, 202, 429, 503].includes(r.status)
    });

    if (!createOk) {
      businessErrors.add(1);
    }

    if (createRes.status === 429 || createRes.status === 503) {
      protectedRejections.add(1);
    }

    if (createRes.status === 202 || createRes.status === 201) {
      const body = createRes.json();
      if (body && body.transaction_id) {
        const inquiryRes = http.get(`${BASE_URL}/transactions/${body.transaction_id}`);
        txInquiryTrend.add(inquiryRes.timings.duration);

        if (!check(inquiryRes, {
          'inquiry valid status': (r) => [200, 404, 429, 503].includes(r.status)
        })) {
          businessErrors.add(1);
        }
      }
    }
  }

  sleep(Math.random() * 0.5 + 0.05);
}

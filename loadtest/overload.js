import http from 'k6/http';
import { check } from 'k6';
import { Counter } from 'k6/metrics';

const BASE_URL = __ENV.BASE_URL || 'http://localhost:8081';

const rejectedByProtection = new Counter('rejected_by_protection');
const unexpectedErrors = new Counter('unexpected_errors');

export const options = {
  scenarios: {
    overload: {
      executor: 'constant-arrival-rate',
      duration: '5m',
      rate: Number(__ENV.RATE || 900),
      timeUnit: '1s',
      preAllocatedVUs: 300,
      maxVUs: 1200
    }
  },
  // SLO Availability: sistem TIDAK BOLEH crash total.
  // 429 & 503 = terkontrol → bukan failure.
  // Threshold: uncontrolled 5xx harus 0; overall http_req_failed < 5%
  // (karena 429/503 dikecualikan via setResponseCallback)
  thresholds: {
    http_req_failed:        ['rate<0.05'],
    unexpected_errors:      ['count<1'],  // SLO: 0% crash
  }
};

http.setResponseCallback(http.expectedStatuses(201, 202, 429, 503));

function randomUserId() {
  return Math.floor(Math.random() * 50000) + 1;
}

function randomAmount() {
  return Math.floor(Math.random() * 250000) + 5000;
}

export default function () {
  const payload = JSON.stringify({ user_id: randomUserId(), amount: randomAmount() });
  const params = { headers: { 'Content-Type': 'application/json' } };

  const res = http.post(`${BASE_URL}/transactions`, payload, params);

  const ok = check(res, {
    'status handled': (r) => [201, 202, 429, 503].includes(r.status)
  });

  if (!ok) {
    unexpectedErrors.add(1);
  }

  if (res.status === 429 || res.status === 503) {
    rejectedByProtection.add(1);
  }
}

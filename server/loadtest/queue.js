import http from 'k6/http'
import { check } from 'k6'
import { Counter } from 'k6/metrics'

const base = __ENV.BASE_URL || 'http://127.0.0.1:8080'
const claimSuccesses = new Counter('claim_successes')

export const options = {
  scenarios: {
    reads: {
      executor: 'constant-arrival-rate',
      rate: 5000,
      timeUnit: '1s',
      duration: '20s',
      preAllocatedVUs: 500,
      maxVUs: 2000,
      exec: 'readQueue'
    },
    same_item_claims: {
      executor: 'shared-iterations',
      vus: 1000,
      iterations: 1000,
      startTime: '2s',
      exec: 'claimOnce'
    }
  },
  thresholds: {
    'http_req_duration{scenario:reads}': ['p(95)<100'],
    'http_req_duration{scenario:same_item_claims}': ['p(95)<200'],
    claim_successes: ['count==1']
  }
}

export function setup() {
  const owner = `load-owner-${Date.now()}`
  const response = http.post(`${base}/api/contents`, JSON.stringify({ body: `压测内容 ${Date.now()}` }), {
    headers: { 'Content-Type': 'application/json', 'X-Fingerprint': owner }
  })
  check(response, { 'setup published': r => r.status === 201 })
  return { id: response.json('item.id') }
}

export function readQueue() {
  const response = http.get(`${base}/api/queue`, { headers: { 'X-Fingerprint': `reader-${__VU}` } })
  check(response, { 'queue read ok': r => r.status === 200 })
}

export function claimOnce(data) {
  http.setResponseCallback(http.expectedStatuses(200, 409))
  const response = http.post(`${base}/api/contents/${data.id}/claim`, null, {
    headers: { 'X-Fingerprint': `claimant-${__VU}-${__ITER}` }
  })
  if (response.status === 200) claimSuccesses.add(1)
}

import http from 'k6/http';
import { check, sleep } from 'k6';
import { Rate, Trend } from 'k6/metrics';
import { randomString } from 'https://jslib.k6.io/k6-utils/1.2.0/index.js';

// Custom metrics
const errorRate = new Rate('errors');
const tokenGenerationTrend = new Trend('token_generation');
const tokenValidationTrend = new Trend('token_validation');
const tokenRevocationTrend = new Trend('token_revocation');

// Test configuration
export const options = {
    scenarios: {
        // Smoke test
        smoke: {
            executor: 'constant-vus',
            vus: 1,
            duration: '1m',
            tags: { test_type: 'smoke' },
        },
        // Load test
        load: {
            executor: 'ramping-vus',
            startVUs: 0,
            stages: [
                { duration: '2m', target: 100 },  // Ramp up
                { duration: '5m', target: 100 },  // Stay at peak
                { duration: '2m', target: 0 },    // Ramp down
            ],
            tags: { test_type: 'load' },
        },
        // Stress test
        stress: {
            executor: 'ramping-vus',
            startVUs: 0,
            stages: [
                { duration: '3m', target: 200 },   // Ramp up to normal load
                { duration: '5m', target: 200 },   // Stay at normal load
                { duration: '3m', target: 500 },   // Ramp up to breaking point
                { duration: '2m', target: 500 },   // Stay at breaking point
                { duration: '2m', target: 0 },     // Scale down
            ],
            tags: { test_type: 'stress' },
        },
        // Spike test
        spike: {
            executor: 'ramping-vus',
            startVUs: 0,
            stages: [
                { duration: '1m', target: 50 },    // Baseline
                { duration: '30s', target: 500 },  // Spike
                { duration: '1m', target: 50 },    // Scale down to baseline
            ],
            tags: { test_type: 'spike' },
        },
        // Soak test
        soak: {
            executor: 'constant-vus',
            vus: 50,
            duration: '30m',
            tags: { test_type: 'soak' },
        },
    },
    thresholds: {
        'token_generation': ['p95<500'],    // 95% of requests should be under 500ms
        'token_validation': ['p95<100'],     // 95% of requests should be under 100ms
        'token_revocation': ['p95<200'],     // 95% of requests should be under 200ms
        'errors': ['rate<0.01'],            // Error rate should be below 1%
        'http_req_duration': ['p95<1000'],   // 95% of requests should be under 1s
    },
};

// Test setup
const BASE_URL = __ENV.BASE_URL || 'http://localhost:8080';
const CLIENT_ID = __ENV.CLIENT_ID || 'test-client';
const CLIENT_SECRET = __ENV.CLIENT_SECRET || 'test-secret';

// Helper functions
function generateTestUser() {
    return {
        username: `user_${randomString(8)}`,
        password: `pass_${randomString(12)}`,
    };
}

function generateTestClaims() {
    return {
        sub: `user_${randomString(8)}`,
        scope: ['read', 'write'],
        exp: Math.floor(Date.now() / 1000) + 3600,
    };
}

// Main test scenarios
export default function() {
    const testUser = generateTestUser();
    const claims = generateTestClaims();

    // 1. Generate Token
    const generateStart = Date.now();
    const generateRes = http.post(`${BASE_URL}/oauth/token`, {
        grant_type: 'client_credentials',
        client_id: CLIENT_ID,
        client_secret: CLIENT_SECRET,
        scope: 'read write',
    });
    tokenGenerationTrend.add(Date.now() - generateStart);

    check(generateRes, {
        'token generated successfully': (r) => r.status === 200,
        'token is present': (r) => r.json('access_token') !== undefined,
    }) || errorRate.add(1);

    if (generateRes.status === 200) {
        const token = generateRes.json('access_token');

        // 2. Validate Token
        const validateStart = Date.now();
        const validateRes = http.post(`${BASE_URL}/oauth/introspect`, {
            token: token,
        }, {
            headers: {
                'Authorization': `Bearer ${token}`,
            },
        });
        tokenValidationTrend.add(Date.now() - validateStart);

        check(validateRes, {
            'token validated successfully': (r) => r.status === 200,
            'token is active': (r) => r.json('active') === true,
        }) || errorRate.add(1);

        // 3. Revoke Token
        const revokeStart = Date.now();
        const revokeRes = http.post(`${BASE_URL}/oauth/revoke`, {
            token: token,
        }, {
            headers: {
                'Authorization': `Bearer ${token}`,
            },
        });
        tokenRevocationTrend.add(Date.now() - revokeStart);

        check(revokeRes, {
            'token revoked successfully': (r) => r.status === 200,
        }) || errorRate.add(1);
    }

    // Random sleep between requests (1-5 seconds)
    sleep(Math.random() * 4 + 1);
}

// Lifecycle hooks
export function setup() {
    // Perform any test setup
    const setupRes = http.post(`${BASE_URL}/test/setup`, {
        client_id: CLIENT_ID,
        client_secret: CLIENT_SECRET,
    });

    check(setupRes, {
        'setup successful': (r) => r.status === 200,
    });

    return { setupTime: Date.now() };
}

export function teardown(data) {
    // Cleanup after tests
    const teardownRes = http.post(`${BASE_URL}/test/teardown`, {
        client_id: CLIENT_ID,
        setup_time: data.setupTime,
    });

    check(teardownRes, {
        'teardown successful': (r) => r.status === 200,
    });
}

// Custom metrics reporting
export function handleSummary(data) {
    return {
        'stdout': textSummary(data, { indent: ' ', enableColors: true }),
        'summary.json': JSON.stringify(data),
        'summary.html': generateHtmlReport(data),
    };
}

// Helper function to generate HTML report
function generateHtmlReport(data) {
    return `
        <!DOCTYPE html>
        <html>
            <head>
                <title>Load Test Report</title>
                <style>
                    body { font-family: Arial, sans-serif; margin: 20px; }
                    table { border-collapse: collapse; width: 100%; }
                    th, td { border: 1px solid #ddd; padding: 8px; text-align: left; }
                    th { background-color: #f2f2f2; }
                    .metric { margin-bottom: 20px; }
                </style>
            </head>
            <body>
                <h1>OAuth2 Module Load Test Report</h1>
                <div class="metric">
                    <h2>Performance Metrics</h2>
                    <table>
                        <tr>
                            <th>Metric</th>
                            <th>Value</th>
                        </tr>
                        <tr>
                            <td>Total Requests</td>
                            <td>${data.metrics.http_reqs}</td>
                        </tr>
                        <tr>
                            <td>Error Rate</td>
                            <td>${(data.metrics.errors.rate * 100).toFixed(2)}%</td>
                        </tr>
                        <tr>
                            <td>95th Percentile Response Time</td>
                            <td>${data.metrics.http_req_duration.p95.toFixed(2)}ms</td>
                        </tr>
                    </table>
                </div>
                <div class="metric">
                    <h2>Token Operations</h2>
                    <table>
                        <tr>
                            <th>Operation</th>
                            <th>95th Percentile</th>
                            <th>Average</th>
                        </tr>
                        <tr>
                            <td>Generation</td>
                            <td>${data.metrics.token_generation.p95.toFixed(2)}ms</td>
                            <td>${data.metrics.token_generation.avg.toFixed(2)}ms</td>
                        </tr>
                        <tr>
                            <td>Validation</td>
                            <td>${data.metrics.token_validation.p95.toFixed(2)}ms</td>
                            <td>${data.metrics.token_validation.avg.toFixed(2)}ms</td>
                        </tr>
                        <tr>
                            <td>Revocation</td>
                            <td>${data.metrics.token_revocation.p95.toFixed(2)}ms</td>
                            <td>${data.metrics.token_revocation.avg.toFixed(2)}ms</td>
                        </tr>
                    </table>
                </div>
            </body>
        </html>
    `;
}
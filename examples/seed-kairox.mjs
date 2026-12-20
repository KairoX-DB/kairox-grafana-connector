#!/usr/bin/env node
// Push sample data for the KairoX Overview dashboard and the query editor examples.
//
// Usage:
//   node examples/seed-kairox.mjs
//   KAIROX_URL=http://localhost:8080 KAIROX_API_KEY=kx_... node examples/seed-kairox.mjs
//
// Environment variables:
//   KAIROX_URL        KairoX root URL (default: http://localhost:8080)
//   KAIROX_API_KEY    Optional API key with write permission for the sample metrics
//   HOURS             Hours of history to write (default: 6)
//   STEP_SECONDS      Seconds between points (default: 30)
//   DRY_RUN           Set to 1 to print the payload summary without sending it
//
// The script uses the write API: POST /api/v1/datapoints.

const baseUrl = (process.env.KAIROX_URL || 'http://localhost:8080').replace(/\/+$/, '');
const apiKey = (process.env.KAIROX_API_KEY || '').trim();
const hours = Number(process.env.HOURS || 6);
const stepSeconds = Number(process.env.STEP_SECONDS || 30);
const dryRun = process.env.DRY_RUN === '1';

if (!Number.isFinite(hours) || hours <= 0 || !Number.isFinite(stepSeconds) || stepSeconds < 1) {
  console.error('HOURS must be > 0 and STEP_SECONDS must be >= 1.');
  process.exit(1);
}

const stepMs = Math.round(stepSeconds * 1000);
const end = Math.floor(Date.now() / stepMs) * stepMs;
const pointCount = Math.floor((hours * 3600) / stepSeconds);

// Small deterministic PRNG so repeated runs produce similar-looking series.
function mulberry32(seed) {
  let state = seed >>> 0;
  return () => {
    state = (state + 0x6d2b79f5) >>> 0;
    let t = state;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

function round(value, digits) {
  const factor = 10 ** digits;
  return Math.round(value * factor) / factor;
}

function clamp(value, min, max) {
  return Math.min(max, Math.max(min, value));
}

function buildSeries(name, tags, seed, valueAt) {
  const random = mulberry32(seed);
  const datapoints = [];
  for (let i = 0; i < pointCount; i++) {
    const timestamp = end - (pointCount - 1 - i) * stepMs;
    const noise = random() * 2 - 1;
    datapoints.push([timestamp, valueAt(i, noise)]);
  }
  return { name, tags, datapoints };
}

const gib = 1024 ** 3;

const metrics = [
  buildSeries('plant.cpu.usage', { host: 'web-01', env: 'prod' }, 101, (i, n) =>
    round(clamp(42 + 14 * Math.sin(i / 50) + 6 * Math.sin(i / 13 + 1) + 3 * n, 0, 100), 2)
  ),
  buildSeries('plant.cpu.usage', { host: 'web-02', env: 'prod' }, 202, (i, n) =>
    round(clamp(61 + 16 * Math.sin(i / 45 + 1.2) + 5 * Math.sin(i / 11) + 3 * n, 0, 100), 2)
  ),
  buildSeries('plant.memory.used', { host: 'web-01', env: 'prod' }, 303, (i, n) =>
    Math.round(2.4 * gib + 0.5 * gib * Math.sin(i / 70) + 0.04 * gib * n)
  ),
  buildSeries('plant.memory.used', { host: 'web-02', env: 'prod' }, 404, (i, n) =>
    Math.round(4.6 * gib + 0.7 * gib * Math.sin(i / 60 + 0.8) + 0.05 * gib * n)
  ),
  buildSeries('plant.boiler.temperature', { site: 'north', unit: 'b1' }, 505, (i, n) =>
    round(482 + 7 * Math.sin(i / 55) + 2 * Math.sin(i / 9) + 0.5 * n, 1)
  ),
  buildSeries('plant.boiler.temperature', { site: 'north', unit: 'b2' }, 606, (i, n) =>
    round(471 + 5 * Math.sin(i / 65 + 0.6) + 0.5 * n, 1)
  ),
  // A 20 minute stop roughly every three hours (at 30 second steps).
  buildSeries('plant.pump.running', { site: 'north', pump: 'p-01' }, 707, (i) => {
    const phase = i % Math.round((3 * 3600) / stepSeconds);
    const stopStart = Math.round((2.5 * 3600) / stepSeconds);
    const stopEnd = stopStart + Math.round((20 * 60) / stepSeconds);
    return !(phase >= stopStart && phase < stopEnd);
  }),
  // Alternates every 30 minutes.
  buildSeries('plant.pump.running', { site: 'north', pump: 'p-02' }, 808, (i) => {
    const halfHour = Math.max(1, Math.round(1800 / stepSeconds));
    return Math.floor(i / halfHour) % 2 === 0;
  }),
  buildSeries('plant.valve.state', { site: 'north', valve: 'v-01' }, 909, (i) => {
    const ninetyMinutes = Math.max(1, Math.round(5400 / stepSeconds));
    return Math.floor(i / ninetyMinutes) % 2 === 0 ? 'OPEN' : 'CLOSED';
  }),
];

const totalPoints = metrics.reduce((sum, metric) => sum + metric.datapoints.length, 0);
const from = new Date(end - (pointCount - 1) * stepMs).toISOString();
const to = new Date(end).toISOString();

console.log(`KairoX: ${baseUrl}`);
console.log(`Series: ${metrics.length}, points per series: ${pointCount}, total points: ${totalPoints}`);
console.log(`Range: ${from} .. ${to} (step ${stepSeconds}s)`);
for (const metric of metrics) {
  console.log(`  ${metric.name} ${JSON.stringify(metric.tags)}`);
}

if (dryRun) {
  console.log('DRY_RUN=1: payload not sent.');
  process.exit(0);
}

const headers = { 'Content-Type': 'application/json', Accept: 'application/json' };
if (apiKey) {
  headers.Authorization = `Bearer ${apiKey}`;
}

let response;
try {
  response = await fetch(`${baseUrl}/api/v1/datapoints`, {
    method: 'POST',
    headers,
    body: JSON.stringify(metrics),
  });
} catch (error) {
  console.error(`Could not reach KairoX at ${baseUrl}: ${error instanceof Error ? error.message : error}`);
  console.error('Check KAIROX_URL and that the server is running.');
  process.exit(1);
}

const body = await response.text();
if (!response.ok) {
  let detail = body.trim();
  try {
    const parsed = JSON.parse(body);
    if (Array.isArray(parsed.errors)) {
      detail = parsed.errors.join('; ');
    } else if (typeof parsed.error === 'string') {
      detail = parsed.error;
    }
  } catch {
    // Keep the raw body as the detail.
  }
  console.error(`KairoX returned HTTP ${response.status}: ${detail || response.statusText}`);
  if (response.status === 401) {
    console.error('Set KAIROX_API_KEY to a key with write permission for the sample metrics.');
  }
  process.exit(1);
}

console.log(`Wrote ${totalPoints} points to KairoX. Open the KairoX Overview dashboard to query them.`);

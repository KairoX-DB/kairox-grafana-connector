import { KairoxAggregator, KairoxQuery, SamplingUnit } from './types';

export type AggregatorParam =
  | 'sampling'
  | 'alignStartTime'
  | 'alignSampling'
  | 'alignEndTime'
  | 'percentile'
  | 'unit'
  | 'factor'
  | 'divisor'
  | 'size'
  | 'trim'
  | 'trimEnds'
  | 'filterOp'
  | 'threshold'
  | 'interpolation'
  | 'state';

export interface AggregatorDef {
  name: string;
  label: string;
  description: string;
  params: AggregatorParam[];
}

const ALIGN_PARAMS: AggregatorParam[] = ['alignStartTime', 'alignSampling', 'alignEndTime'];

/**
 * Aggregators exposed in the query editor. `save_as` (writes data) and `score`
 * (needs a list of thresholds) are intentionally left out.
 */
export const AGGREGATORS: AggregatorDef[] = [
  { name: 'avg', label: 'Average', description: 'Mean of each time bucket.', params: ['sampling', ...ALIGN_PARAMS] },
  { name: 'count', label: 'Count', description: 'Number of points in each time bucket.', params: ['sampling', ...ALIGN_PARAMS] },
  { name: 'dev', label: 'Standard deviation', description: 'Sample standard deviation of each time bucket.', params: ['sampling', ...ALIGN_PARAMS] },
  { name: 'diff', label: 'Difference', description: 'Difference from the previous point.', params: [] },
  { name: 'div', label: 'Divide', description: 'Divide each value by a divisor.', params: ['divisor'] },
  {
    name: 'duration_in_state',
    label: 'Duration in state (KairoX)',
    description: 'How long the value equalled a state in each bucket.',
    params: ['sampling', 'state', 'unit'],
  },
  { name: 'filter', label: 'Filter', description: 'Drop points that match a comparison with a threshold.', params: ['filterOp', 'threshold'] },
  { name: 'first', label: 'First', description: 'First value of each time bucket.', params: ['sampling', ...ALIGN_PARAMS] },
  { name: 'gaps', label: 'Gaps', description: 'Add a null point at the start of every empty bucket.', params: ['sampling', 'trimEnds'] },
  { name: 'interpolate', label: 'Interpolate (KairoX)', description: 'Value at each bucket start, interpolated between the surrounding points.', params: ['sampling', 'interpolation'] },
  { name: 'last', label: 'Last', description: 'Last value of each time bucket.', params: ['sampling', ...ALIGN_PARAMS] },
  { name: 'least_squares', label: 'Least squares', description: 'Two points on the line that best fits each time bucket.', params: ['sampling', ...ALIGN_PARAMS] },
  { name: 'max', label: 'Maximum', description: 'Largest value of each time bucket.', params: ['sampling', ...ALIGN_PARAMS] },
  { name: 'min', label: 'Minimum', description: 'Smallest value of each time bucket.', params: ['sampling', ...ALIGN_PARAMS] },
  { name: 'percentile', label: 'Percentile', description: 'Value at a percentile of each time bucket.', params: ['sampling', ...ALIGN_PARAMS, 'percentile'] },
  { name: 'rate', label: 'Rate', description: 'Change per unit of time between consecutive points.', params: ['unit'] },
  { name: 'sampler', label: 'Sampler', description: 'Each value scaled to a per-unit amount over the time since the previous point.', params: ['unit'] },
  { name: 'scale', label: 'Scale', description: 'Multiply each value by a factor.', params: ['factor'] },
  { name: 'sma', label: 'Moving average (SMA)', description: 'Simple moving average of the last N points.', params: ['size'] },
  { name: 'sum', label: 'Sum', description: 'Sum of each time bucket.', params: ['sampling', ...ALIGN_PARAMS] },
  { name: 'trim', label: 'Trim', description: 'Drop the first, the last, or both endpoints.', params: ['trim'] },
  { name: 'twa', label: 'Time-weighted average (KairoX)', description: 'Average of each bucket weighted by how long each value lasted.', params: ['sampling', 'interpolation'] },
  { name: 'at_time', label: 'At time (KairoX)', description: 'The value at each bucket start, holding the last point before it.', params: ['sampling'] },
];

export const DEFAULT_SAMPLING_UNIT: SamplingUnit = 'minutes';
export const DEFAULT_TIMEOUT_SECONDS = 30;

export const SAMPLING_UNITS: Array<{ label: string; value: SamplingUnit }> = [
  { label: 'ms', value: 'milliseconds' },
  { label: 's', value: 'seconds' },
  { label: 'min', value: 'minutes' },
  { label: 'h', value: 'hours' },
  { label: 'd', value: 'days' },
  { label: 'weeks', value: 'weeks' },
  { label: 'months', value: 'months' },
  { label: 'years', value: 'years' },
];

export const FILTER_OPS: Array<{ label: string; value: NonNullable<KairoxAggregator['filterOp']> }> = [
  { label: '> (gt)', value: 'gt' },
  { label: '>= (gte)', value: 'gte' },
  { label: '< (lt)', value: 'lt' },
  { label: '<= (lte)', value: 'lte' },
  { label: '= (equal)', value: 'equal' },
  { label: '!= (ne)', value: 'ne' },
];

export function getAggregatorDef(name: string): AggregatorDef | undefined {
  return AGGREGATORS.find((aggregator) => aggregator.name === name);
}

/** Create an aggregator with defaults for the parameters it supports. */
export function newAggregator(name: string): KairoxAggregator {
  const def = getAggregatorDef(name);
  const aggregator: KairoxAggregator = { name };

  if (!def) {
    return aggregator;
  }

  for (const param of def.params) {
    switch (param) {
      case 'sampling':
        aggregator.samplingValue = 1;
        aggregator.samplingUnit = DEFAULT_SAMPLING_UNIT;
        break;
      case 'alignStartTime':
        aggregator.alignStartTime = true;
        break;
      case 'percentile':
        aggregator.percentile = 0.95;
        break;
      case 'unit':
        aggregator.unit = name === 'duration_in_state' ? 'milliseconds' : 'seconds';
        break;
      case 'factor':
        aggregator.factor = 1;
        break;
      case 'divisor':
        aggregator.divisor = 1;
        break;
      case 'size':
        aggregator.size = 10;
        break;
      case 'trim':
        aggregator.trim = 'both';
        break;
      case 'filterOp':
        aggregator.filterOp = 'gt';
        break;
      case 'threshold':
        aggregator.threshold = 0;
        break;
      case 'interpolation':
        aggregator.interpolation = 'linear';
        break;
      case 'state':
        aggregator.state = '1';
        break;
    }
  }

  return aggregator;
}

/** Parse the comma separated tag values field. */
export function parseTagValues(raw: string): string[] {
  return raw
    .split(',')
    .map((value) => value.trim())
    .filter((value) => value.length > 0);
}

/** Join tag values, removing duplicates and empty entries. */
export function joinTagValues(values: string[]): string {
  const unique: string[] = [];
  for (const value of values) {
    const trimmed = value.trim();
    if (trimmed && !unique.includes(trimmed)) {
      unique.push(trimmed);
    }
  }
  return unique.join(', ');
}

/**
 * Client-side checks that mirror the backend validation. They let the query
 * editor show a warning before Grafana sends the query to KairoX.
 */
export function validateQuery(query: KairoxQuery): string[] {
  const errors: string[] = [];

  (query.tags ?? []).forEach((tag, index) => {
    const key = tag.key?.trim() ?? '';
    const values = parseTagValues(tag.values ?? '');
    if (key && values.length === 0) {
      errors.push(`Tag filter "${key}" needs at least one value.`);
    } else if (!key && values.length > 0) {
      errors.push(`Tag filter ${index + 1} has a value but no tag name.`);
    }
  });

  (query.aggregators ?? []).forEach((aggregator, index) => {
    const label = `Aggregator ${index + 1} (${aggregator.name})`;

    if (
      aggregator.samplingValue !== undefined &&
      (!Number.isInteger(aggregator.samplingValue) || aggregator.samplingValue < 1)
    ) {
      errors.push(`${label}: sampling must be a whole number of at least 1.`);
    }
    if (aggregator.alignStartTime && aggregator.alignEndTime) {
      errors.push(`${label}: "Align start" and "Align end" cannot both be enabled.`);
    }
    if (
      aggregator.name === 'percentile' &&
      (aggregator.percentile === undefined || aggregator.percentile <= 0 || aggregator.percentile > 1)
    ) {
      errors.push(`${label}: percentile must be greater than 0 and at most 1.`);
    }
    if (aggregator.name === 'scale' && aggregator.factor === undefined) {
      errors.push(`${label}: enter a factor.`);
    }
    if (aggregator.name === 'div') {
      if (aggregator.divisor === undefined) {
        errors.push(`${label}: enter a divisor.`);
      } else if (aggregator.divisor === 0) {
        errors.push(`${label}: divisor must not be zero.`);
      }
    }
    if (
      aggregator.name === 'sma' &&
      (aggregator.size === undefined || !Number.isInteger(aggregator.size) || aggregator.size < 1)
    ) {
      errors.push(`${label}: size must be a whole number of at least 1.`);
    }
    if (aggregator.name === 'filter' && aggregator.threshold === undefined) {
      errors.push(`${label}: enter a threshold.`);
    }
    if (aggregator.name === 'duration_in_state' && !aggregator.state?.trim()) {
      errors.push(`${label}: enter a state (a number, true/false, or text).`);
    }
  });

  if (query.acrossSeries?.length && !query.autoSample && !hasSharedBuckets(query.aggregators ?? [])) {
    errors.push(ACROSS_NEEDS_SAMPLING);
  }

  if (query.limit !== undefined && query.limit !== null && (!Number.isInteger(query.limit) || query.limit < 0)) {
    errors.push('Limit must be a whole number of 0 or more.');
  }

  return errors;
}

const ACROSS_NEEDS_SAMPLING =
  'Across series needs an aggregator with a sampling, such as Average, so that all series share time buckets (Gaps and Least squares do not count).';

/**
 * True when the aggregators give every series the same timestamps, which
 * across series needs. Mirrors hasSharedBuckets in pkg/plugin/query.go.
 */
export function hasSharedBuckets(aggregators: KairoxAggregator[]): boolean {
  const last = aggregators.filter((aggregator) => aggregator.name !== 'gaps' && hasSamplingWindow(aggregator)).pop();
  return last !== undefined && last.name !== 'least_squares';
}

/** True when the limit is unset or a whole number >= 0. */
export function isValidLimit(limit: number | undefined): boolean {
  return limit === undefined || limit === null || (Number.isInteger(limit) && limit >= 0);
}

/** Aggregators that bucket points by a sampling window. */
export function isRangeAggregator(aggregator: KairoxAggregator): boolean {
  return getAggregatorDef(aggregator.name)?.params.includes('alignStartTime') ?? false;
}

/** Aggregators that carry a sampling window (range aggregators plus gaps, twa, interpolate, at_time, duration_in_state). */
export function hasSamplingWindow(aggregator: KairoxAggregator): boolean {
  return getAggregatorDef(aggregator.name)?.params.includes('sampling') ?? false;
}

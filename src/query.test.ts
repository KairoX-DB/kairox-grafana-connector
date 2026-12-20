import {
  AGGREGATORS,
  DEFAULT_SAMPLING_UNIT,
  DEFAULT_TIMEOUT_SECONDS,
  getAggregatorDef,
  joinTagValues,
  newAggregator,
  parseTagValues,
  validateQuery,
} from './query';
import { KairoxQuery } from './types';

describe('aggregator definitions', () => {
  it('has unique names and every name has a definition', () => {
    const names = AGGREGATORS.map((aggregator) => aggregator.name);
    expect(new Set(names).size).toBe(names.length);
    for (const name of names) {
      expect(getAggregatorDef(name)).toBeDefined();
      expect(getAggregatorDef(name)?.params.length).toBeGreaterThanOrEqual(0);
    }
    expect(getAggregatorDef('not-an-aggregator')).toBeUndefined();
  });

  it('does not expose write capable or list configured aggregators', () => {
    expect(getAggregatorDef('save_as')).toBeUndefined();
    expect(getAggregatorDef('score')).toBeUndefined();
  });

  it('uses seconds as the default rate unit and milliseconds for duration_in_state', () => {
    expect(DEFAULT_SAMPLING_UNIT).toBe('minutes');
    expect(DEFAULT_TIMEOUT_SECONDS).toBe(30);
    expect(newAggregator('rate').unit).toBe('seconds');
    expect(newAggregator('sampler').unit).toBe('seconds');
    expect(newAggregator('duration_in_state').unit).toBe('milliseconds');
  });
});

describe('newAggregator', () => {
  it('returns a bare aggregator for unknown names', () => {
    expect(newAggregator('custom')).toEqual({ name: 'custom' });
  });

  it('fills defaults for every supported parameter', () => {
    expect(newAggregator('avg')).toEqual({
      name: 'avg',
      samplingValue: 1,
      samplingUnit: 'minutes',
      alignStartTime: true,
    });
    expect(newAggregator('gaps')).toEqual({ name: 'gaps', samplingValue: 1, samplingUnit: 'minutes' });
    expect(newAggregator('percentile')).toEqual({
      name: 'percentile',
      samplingValue: 1,
      samplingUnit: 'minutes',
      alignStartTime: true,
      percentile: 0.95,
    });
    expect(newAggregator('rate')).toEqual({ name: 'rate', unit: 'seconds' });
    expect(newAggregator('duration_in_state')).toEqual({
      name: 'duration_in_state',
      samplingValue: 1,
      samplingUnit: 'minutes',
      state: '1',
      unit: 'milliseconds',
    });
    expect(newAggregator('interpolate')).toEqual({
      name: 'interpolate',
      samplingValue: 1,
      samplingUnit: 'minutes',
      interpolation: 'linear',
    });
    expect(newAggregator('at_time')).toEqual({ name: 'at_time', samplingValue: 1, samplingUnit: 'minutes' });
    expect(newAggregator('scale')).toEqual({ name: 'scale', factor: 1 });
    expect(newAggregator('div')).toEqual({ name: 'div', divisor: 1 });
    expect(newAggregator('sma')).toEqual({ name: 'sma', size: 10 });
    expect(newAggregator('trim')).toEqual({ name: 'trim', trim: 'both' });
    expect(newAggregator('filter')).toEqual({ name: 'filter', filterOp: 'gt', threshold: 0 });
    expect(newAggregator('diff')).toEqual({ name: 'diff' });
  });
});

describe('tag value helpers', () => {
  it('splits, trims and drops empty values', () => {
    expect(parseTagValues(' a, b ,, a , ')).toEqual(['a', 'b', 'a']);
    expect(parseTagValues('')).toEqual([]);
    expect(parseTagValues(' , ')).toEqual([]);
  });

  it('joins values with deduplication', () => {
    expect(joinTagValues([' a', 'b ', 'a', '', '  ', 'c'])).toBe('a, b, c');
    expect(joinTagValues([])).toBe('');
  });
});

describe('validateQuery', () => {
  it('accepts a valid query', () => {
    const query: KairoxQuery = {
      refId: 'A',
      metric: 'cpu.load',
      tags: [{ key: 'host', values: 'a, b' }],
      aggregators: [
        newAggregator('avg'),
        newAggregator('percentile'),
        newAggregator('scale'),
        newAggregator('div'),
        newAggregator('sma'),
        newAggregator('filter'),
        newAggregator('duration_in_state'),
      ],
      groupBy: ['host'],
      order: 'asc',
      limit: 10,
    };
    expect(validateQuery(query)).toEqual([]);
  });

  it('reports incomplete tag filters', () => {
    expect(validateQuery({ refId: 'A', metric: 'm', tags: [{ key: 'host', values: ' , ' }] })).toEqual([
      'Tag filter "host" needs at least one value.',
    ]);
    expect(validateQuery({ refId: 'A', metric: 'm', tags: [{ key: ' ', values: 'a' }] })).toEqual([
      'Tag filter 1 has a value but no tag name.',
    ]);
    // An empty row that was just added is not an error yet.
    expect(validateQuery({ refId: 'A', metric: 'm', tags: [{ key: '', values: '' }] })).toEqual([]);
  });

  it('reports invalid aggregator parameters', () => {
    const query: KairoxQuery = {
      refId: 'A',
      metric: 'm',
      aggregators: [
        { name: 'avg', samplingValue: 1.5, samplingUnit: 'minutes' },
        { name: 'percentile', percentile: 0 },
        { name: 'scale' },
        { name: 'div', divisor: 0 },
        { name: 'div' },
        { name: 'sma', size: 2.5 },
        { name: 'filter', filterOp: 'gt' },
        { name: 'duration_in_state', state: '  ' },
        { name: 'avg', samplingValue: 0 },
      ],
    };

    expect(validateQuery(query)).toEqual([
      'Aggregator 1 (avg): sampling must be a whole number of at least 1.',
      'Aggregator 2 (percentile): percentile must be greater than 0 and at most 1.',
      'Aggregator 3 (scale): enter a factor.',
      'Aggregator 4 (div): divisor must not be zero.',
      'Aggregator 5 (div): enter a divisor.',
      'Aggregator 6 (sma): size must be a whole number of at least 1.',
      'Aggregator 7 (filter): enter a threshold.',
      'Aggregator 8 (duration_in_state): enter a state (a number, true/false, or text).',
      'Aggregator 9 (avg): sampling must be a whole number of at least 1.',
    ]);
  });

  it('accepts boundary values', () => {
    const query: KairoxQuery = {
      refId: 'A',
      metric: 'm',
      aggregators: [
        { name: 'avg', samplingValue: 1, samplingUnit: 'minutes' },
        { name: 'percentile', percentile: 1 },
        { name: 'div', divisor: -2 },
        { name: 'sma', size: 1 },
        { name: 'filter', threshold: 0 },
        { name: 'duration_in_state', state: 'RUNNING' },
        { name: 'scale', factor: 0 },
      ],
    };
    expect(validateQuery(query)).toEqual([]);
  });
});

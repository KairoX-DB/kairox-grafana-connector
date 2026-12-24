import { CoreApp, DataQueryRequest, DataSourceInstanceSettings } from '@grafana/data';

import { DataSource } from './datasource';
import { DEFAULT_QUERY, KairoxDataSourceOptions, KairoxQuery } from './types';

jest.mock('@grafana/runtime', () => {
  const replace = jest.fn((value: string) => value);
  const getResource = jest.fn();
  const superQuery = jest.fn();

  class DataSourceWithBackend {
    instanceSettings: unknown;

    constructor(instanceSettings: unknown) {
      this.instanceSettings = instanceSettings;
    }

    getResource(...args: unknown[]) {
      return getResource(...args);
    }

    query(request: unknown) {
      return superQuery(request);
    }
  }

  return {
    DataSourceWithBackend,
    getTemplateSrv: () => ({ replace }),
    __mock: { replace, getResource, superQuery },
  };
});

const runtimeMock = jest.requireMock('@grafana/runtime') as {
  __mock: { replace: jest.Mock; getResource: jest.Mock; superQuery: jest.Mock };
};

function createDatasource(): DataSource {
  const instanceSettings = {
    url: 'http://localhost:8080',
    jsonData: {},
  } as DataSourceInstanceSettings<KairoxDataSourceOptions>;
  return new DataSource(instanceSettings);
}

describe('DataSource', () => {
  beforeEach(() => {
    runtimeMock.__mock.replace.mockClear();
    runtimeMock.__mock.getResource.mockReset();
    runtimeMock.__mock.superQuery.mockReset();
    runtimeMock.__mock.replace.mockReset();
    runtimeMock.__mock.replace.mockImplementation((value: string) => value);
  });

  it('returns the default query and filters only blank metrics', () => {
    const datasource = createDatasource();

    expect(datasource.getDefaultQuery(CoreApp.Dashboard)).toEqual(DEFAULT_QUERY);
    expect(datasource.filterQuery({ refId: 'A', metric: 'cpu.load' })).toBe(true);
    expect(datasource.filterQuery({ refId: 'A', metric: '   ' })).toBe(false);
    expect(datasource.filterQuery({ refId: 'A', metric: '' })).toBe(false);
  });

  it('interpolates template variables in metric, alias, tags and group by', () => {
    runtimeMock.__mock.replace.mockImplementation((value: string) =>
      value
        .replace('$metric', 'cpu.load')
        .replace('$alias', 'CPU')
        .replace('$tagKey', 'host')
        .replace('$host', 'web-1')
        .replace('$env', 'prod')
    );

    const datasource = createDatasource();
    const query: KairoxQuery = {
      refId: 'A',
      metric: '$metric',
      alias: '$alias {{host}}',
      tags: [{ key: '$tagKey', values: '$host, $env' }],
      groupBy: ['$host'],
      aggregators: [{ name: 'avg', samplingValue: 1, samplingUnit: 'minutes', alignStartTime: true }],
      order: 'desc',
      limit: 5,
    };

    const result = datasource.applyTemplateVariables(query, {});

    expect(result).toEqual({
      refId: 'A',
      metric: 'cpu.load',
      alias: 'CPU {{host}}',
      tags: [{ key: 'host', values: 'web-1, prod' }],
      groupBy: ['web-1'],
      aggregators: query.aggregators,
      order: 'desc',
      limit: 5,
    });
    expect(runtimeMock.__mock.replace).toHaveBeenCalledWith('$metric', {});
    expect(runtimeMock.__mock.replace).toHaveBeenCalledWith('$alias {{host}}', {});
    expect(runtimeMock.__mock.replace).toHaveBeenCalledWith('$tagKey', {});
    expect(runtimeMock.__mock.replace).toHaveBeenCalledWith('$host, $env', {}, 'csv');
    expect(runtimeMock.__mock.replace).toHaveBeenCalledWith('$host', {}, 'csv');
  });

  it('leaves absent optional fields undefined during interpolation', () => {
    runtimeMock.__mock.replace.mockImplementation((value: string) => value);
    const datasource = createDatasource();

    const result = datasource.applyTemplateVariables({ refId: 'B', metric: 'cpu' }, {});

    expect(result.alias).toBeUndefined();
    expect(result.tags).toBeUndefined();
    expect(result.groupBy).toBeUndefined();
    expect(result.metric).toBe('cpu');
  });

  it('loads metrics, tag names and tag values through backend resources', async () => {
    const datasource = createDatasource();

    runtimeMock.__mock.getResource.mockResolvedValueOnce({ results: ['cpu', 'mem'] });
    await expect(datasource.listMetricNames()).resolves.toEqual(['cpu', 'mem']);
    expect(runtimeMock.__mock.getResource).toHaveBeenLastCalledWith('/metrics');

    runtimeMock.__mock.getResource.mockResolvedValueOnce({ results: ['cpu.total'] });
    await expect(datasource.listMetricNames('cpu')).resolves.toEqual(['cpu.total']);
    expect(runtimeMock.__mock.getResource).toHaveBeenLastCalledWith('/metrics', { prefix: 'cpu' });

    runtimeMock.__mock.getResource.mockResolvedValueOnce({ results: ['host', 'dc'] });
    await expect(datasource.listTagNames()).resolves.toEqual(['host', 'dc']);
    expect(runtimeMock.__mock.getResource).toHaveBeenLastCalledWith('/tagnames');

    runtimeMock.__mock.getResource.mockResolvedValueOnce({ results: ['web-1', 'web-2'] });
    await expect(datasource.listTagValues()).resolves.toEqual(['web-1', 'web-2']);
    expect(runtimeMock.__mock.getResource).toHaveBeenLastCalledWith('/tagvalues');
  });

  it('returns an empty list for unexpected resource responses and propagates errors', async () => {
    const datasource = createDatasource();

    runtimeMock.__mock.getResource.mockResolvedValueOnce({ unexpected: true });
    await expect(datasource.listMetricNames()).resolves.toEqual([]);

    runtimeMock.__mock.getResource.mockRejectedValueOnce(new Error('Forbidden'));
    await expect(datasource.listTagNames()).rejects.toThrow('Forbidden');
  });

  describe('multi-value template variables', () => {
    // Mimics Grafana: glob by default ({a,b}), csv when asked.
    const variables: Record<string, string[]> = {
      host: ['web-1', 'web-2'],
      tag: ['dc', 'rack'],
      one: ['solo'],
      all: ['a', 'b', 'c'],
    };
    const format = (values: string[], fmt?: string) =>
      values.length === 1 ? values[0] : fmt === 'csv' ? values.join(',') : `{${values.join(',')}}`;

    beforeEach(() => {
      runtimeMock.__mock.replace.mockImplementation((value: string, _vars: unknown, fmt?: string) =>
        value.replace(/\$(\w+)/g, (_m, name: string) => format(variables[name] ?? [name], fmt))
      );
    });

    it('formats tag values and group by entries as csv', () => {
      const result = createDatasource().applyTemplateVariables(
        {
          refId: 'A',
          metric: 'cpu',
          tags: [{ key: 'host', values: '$host' }],
          groupBy: ['$tag'],
        },
        {}
      );

      expect(result.tags).toEqual([{ key: 'host', values: 'web-1,web-2' }]);
      expect(result.groupBy).toEqual(['dc', 'rack']);
    });

    it('trims, drops empties and dedupes group by entries', () => {
      const result = createDatasource().applyTemplateVariables(
        { refId: 'A', metric: 'cpu', groupBy: ['$tag', ' dc ', '', '$one', 'solo'] },
        {}
      );

      expect(result.groupBy).toEqual(['dc', 'rack', 'solo']);
    });

    it('keeps single values and uses glob formatting for the metric', () => {
      const result = createDatasource().applyTemplateVariables(
        { refId: 'A', metric: 'cpu.$one', tags: [{ key: 'host', values: '$one' }] },
        {}
      );

      expect(result.metric).toBe('cpu.solo');
      expect(result.tags).toEqual([{ key: 'host', values: 'solo' }]);
    });
  });

  describe('query() time zone', () => {
    function run(timezone: string, targets: KairoxQuery[]) {
      createDatasource().query({ timezone, targets } as unknown as DataQueryRequest<KairoxQuery>);
      return runtimeMock.__mock.superQuery.mock.calls[0][0].targets as KairoxQuery[];
    }

    it('fills the dashboard time zone unless the user set one', () => {
      const targets = run('Asia/Kolkata', [
        { refId: 'A', metric: 'a' },
        { refId: 'B', metric: 'b', timeZone: 'Europe/Paris' },
        { refId: 'C', metric: 'c', timeZone: '  ' },
      ]);

      expect(targets.map((t) => t.timeZone)).toEqual(['Asia/Kolkata', 'Europe/Paris', 'Asia/Kolkata']);
    });

    it('maps utc and browser time zones', () => {
      expect(run('utc', [{ refId: 'A', metric: 'a' }])[0].timeZone).toBe('UTC');
      runtimeMock.__mock.superQuery.mockReset();
      const browser = Intl.DateTimeFormat().resolvedOptions().timeZone;
      expect(run('browser', [{ refId: 'A', metric: 'a' }])[0].timeZone).toBe(browser);
      runtimeMock.__mock.superQuery.mockReset();
      expect(run('', [{ refId: 'A', metric: 'a' }])[0].timeZone).toBe(browser);
    });
  });

  it('loads scoped tags for a metric with an optional time range', async () => {
    const datasource = createDatasource();
    runtimeMock.__mock.getResource.mockResolvedValue({ tags: { host: ['a', 'b'], dc: ['x'] } });

    await expect(datasource.listMetricTags('cpu', { from: 1, to: 2 })).resolves.toEqual({
      host: ['a', 'b'],
      dc: ['x'],
    });
    expect(runtimeMock.__mock.getResource).toHaveBeenLastCalledWith('/tags', { metric: 'cpu', from: 1, to: 2 });

    await datasource.listMetricTags('cpu');
    expect(runtimeMock.__mock.getResource).toHaveBeenLastCalledWith('/tags', { metric: 'cpu' });

    runtimeMock.__mock.getResource.mockResolvedValue({ nope: 1 });
    await expect(datasource.listMetricTags('cpu')).resolves.toEqual({});
  });
});

import { CoreApp, DataSourceInstanceSettings } from '@grafana/data';

import { DataSource } from './datasource';
import { DEFAULT_QUERY, KairoxDataSourceOptions, KairoxQuery } from './types';

jest.mock('@grafana/runtime', () => {
  const replace = jest.fn((value: string) => value);
  const getResource = jest.fn();

  class DataSourceWithBackend {
    instanceSettings: unknown;

    constructor(instanceSettings: unknown) {
      this.instanceSettings = instanceSettings;
    }

    getResource(...args: unknown[]) {
      return getResource(...args);
    }
  }

  return {
    DataSourceWithBackend,
    getTemplateSrv: () => ({ replace }),
    __mock: { replace, getResource },
  };
});

const runtimeMock = jest.requireMock('@grafana/runtime') as {
  __mock: { replace: jest.Mock; getResource: jest.Mock };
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
    expect(runtimeMock.__mock.replace).toHaveBeenCalledWith('$host, $env', {});
    expect(runtimeMock.__mock.replace).toHaveBeenCalledWith('$host', {});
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
});

import { CoreApp, DataSourceInstanceSettings, ScopedVars } from '@grafana/data';
import { DataSourceWithBackend, getTemplateSrv } from '@grafana/runtime';

import { DEFAULT_QUERY, KairoxDataSourceOptions, KairoxQuery } from './types';
import { parseListResponse } from './utils';

export class DataSource extends DataSourceWithBackend<KairoxQuery, KairoxDataSourceOptions> {
  constructor(instanceSettings: DataSourceInstanceSettings<KairoxDataSourceOptions>) {
    super(instanceSettings);
  }

  getDefaultQuery(_: CoreApp): Partial<KairoxQuery> {
    return DEFAULT_QUERY;
  }

  filterQuery(query: KairoxQuery): boolean {
    return Boolean(query.metric && query.metric.trim());
  }

  applyTemplateVariables(query: KairoxQuery, scopedVars: ScopedVars): KairoxQuery {
    const replace = (value: string) => getTemplateSrv().replace(value, scopedVars);

    return {
      ...query,
      metric: replace(query.metric ?? ''),
      alias: query.alias ? replace(query.alias) : query.alias,
      tags: query.tags?.map((tag) => ({
        key: replace(tag.key ?? ''),
        values: replace(tag.values ?? ''),
      })),
      groupBy: query.groupBy?.map((tag) => replace(tag)),
    };
  }

  // The names are prefixed with "list" so they do not collide with the
  // DataSourceApi methods getTagKeys/getTagValues used for variable queries.
  async listMetricNames(prefix?: string): Promise<string[]> {
    const response = prefix ? await this.getResource('/metrics', { prefix }) : await this.getResource('/metrics');
    return parseListResponse(response);
  }

  async listTagNames(): Promise<string[]> {
    return parseListResponse(await this.getResource('/tagnames'));
  }

  async listTagValues(): Promise<string[]> {
    return parseListResponse(await this.getResource('/tagvalues'));
  }
}

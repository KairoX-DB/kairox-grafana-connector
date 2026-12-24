import type { Observable } from 'rxjs';
import { CoreApp, DataQueryRequest, DataQueryResponse, DataSourceInstanceSettings, ScopedVars } from '@grafana/data';
import { DataSourceWithBackend, getTemplateSrv } from '@grafana/runtime';

import { DEFAULT_QUERY, KairoxDataSourceOptions, KairoxQuery } from './types';
import { parseListResponse, parseScopedTags, resolveTimeZone } from './utils';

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

  query(request: DataQueryRequest<KairoxQuery>): Observable<DataQueryResponse> {
    const dashboardZone = resolveTimeZone(request.timezone);
    const targets = request.targets.map((target) =>
      target.timeZone?.trim() || !dashboardZone ? target : { ...target, timeZone: dashboardZone }
    );
    return super.query({ ...request, targets });
  }

  applyTemplateVariables(query: KairoxQuery, scopedVars: ScopedVars): KairoxQuery {
    const replace = (value: string) => getTemplateSrv().replace(value, scopedVars);
    // Grafana's default (glob) format turns multi-value variables into {a,b},
    // which cannot be split on commas. csv gives a,b.
    const replaceCsv = (value: string) => getTemplateSrv().replace(value, scopedVars, 'csv');

    return {
      ...query,
      metric: replace(query.metric ?? ''),
      alias: query.alias ? replace(query.alias) : query.alias,
      tags: query.tags?.map((tag) => ({
        key: replace(tag.key ?? ''),
        values: replaceCsv(tag.values ?? ''),
      })),
      groupBy: query.groupBy ? splitUnique(query.groupBy.map(replaceCsv)) : query.groupBy,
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

  /** Tag names and values seen on one metric, optionally limited to a time range (ms). */
  async listMetricTags(metric: string, range?: { from: number; to: number }): Promise<Record<string, string[]>> {
    const params: Record<string, string | number> = { metric };
    if (range) {
      params.from = range.from;
      params.to = range.to;
    }
    return parseScopedTags(await this.getResource('/tags', params));
  }

  async listTagValues(): Promise<string[]> {
    return parseListResponse(await this.getResource('/tagvalues'));
  }
}

/** Split entries on commas, trim, and drop empty and duplicate items. */
function splitUnique(entries: string[]): string[] {
  const result: string[] = [];
  for (const entry of entries) {
    for (const part of entry.split(',')) {
      const name = part.trim();
      if (name && !result.includes(name)) {
        result.push(name);
      }
    }
  }
  return result;
}

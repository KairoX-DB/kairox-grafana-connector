import { DataSourceJsonData } from '@grafana/data';
import { DataQuery } from '@grafana/schema';

export type AuthType = 'none' | 'apiKey' | 'basic';

export type SamplingUnit =
  | 'milliseconds'
  | 'seconds'
  | 'minutes'
  | 'hours'
  | 'days'
  | 'weeks'
  | 'months'
  | 'years';

export type FilterOp = 'lt' | 'lte' | 'gt' | 'gte' | 'equal' | 'ne';

/**
 * One entry of the KairoX aggregator chain. Only the fields that apply to the
 * selected aggregator are sent to KairoX.
 */
export interface KairoxAggregator {
  name: string;
  samplingValue?: number;
  samplingUnit?: SamplingUnit;
  alignStartTime?: boolean;
  percentile?: number;
  /** Result unit for rate, sampler and duration_in_state. */
  unit?: SamplingUnit;
  factor?: number;
  divisor?: number;
  size?: number;
  trim?: 'first' | 'last' | 'both';
  filterOp?: FilterOp;
  threshold?: number;
  interpolation?: 'linear' | 'step';
  /** State to time for duration_in_state: a number, true/false, or text. */
  state?: string;
}

export interface KairoxTagFilter {
  key: string;
  /** Comma separated list of accepted tag values. */
  values: string;
}

export interface KairoxQuery extends DataQuery {
  metric: string;
  tags?: KairoxTagFilter[];
  aggregators?: KairoxAggregator[];
  /** Tag names to group series by. */
  groupBy?: string[];
  alias?: string;
  order?: '' | 'asc' | 'desc';
  limit?: number;
}

export const DEFAULT_QUERY: Partial<KairoxQuery> = {
  metric: '',
  tags: [],
  aggregators: [],
  groupBy: [],
};

export interface KairoxDataSourceOptions extends DataSourceJsonData {
  authType?: AuthType;
  basicUser?: string;
  tlsSkipVerify?: boolean;
  timeoutSeconds?: number;
}

export interface KairoxSecureJsonData {
  apiKey?: string;
  basicAuthPassword?: string;
}

/** Response of the backend metadata resources (metrics, tagnames, tagvalues). */
export interface KairoxListResponse {
  results: string[];
}

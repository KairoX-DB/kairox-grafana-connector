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
  alignSampling?: boolean;
  alignEndTime?: boolean;
  percentile?: number;
  /** Result unit for rate, sampler and duration_in_state. */
  unit?: SamplingUnit;
  factor?: number;
  divisor?: number;
  size?: number;
  trim?: 'first' | 'last' | 'both';
  filterOp?: FilterOp;
  threshold?: number;
  /** gaps: leave out empty buckets before the first point and after the last one. */
  trimEnds?: boolean;
  interpolation?: 'linear' | 'step';
  /** State to time for duration_in_state: a number, true/false, or text. */
  state?: string;
}

export interface KairoxTagFilter {
  key: string;
  /** Comma separated list of accepted tag values. */
  values: string;
}

export const AUTO_SAMPLE_AGGREGATORS = ['avg', 'min', 'max', 'sum', 'count', 'first', 'last'] as const;
export type AutoSampleAggregator = (typeof AUTO_SAMPLE_AGGREGATORS)[number];

export const ACROSS_AGGREGATORS = ['avg', 'min', 'max', 'sum', 'count'] as const;
export type AcrossAggregator = (typeof ACROSS_AGGREGATORS)[number];

export interface KairoxQuery extends DataQuery {
  metric: string;
  tags?: KairoxTagFilter[];
  aggregators?: KairoxAggregator[];
  /**
   * Run the aggregators on each series, then combine the series of a group per time bucket with
   * each of these. Empty mixes the readings of all series in a group before aggregating.
   */
  acrossSeries?: AcrossAggregator[];
  /** Tag names to group series by. */
  groupBy?: string[];
  alias?: string;
  order?: '' | 'asc' | 'desc';
  limit?: number;
  /** IANA time zone. Empty means the dashboard time zone (filled in by the data source). */
  timeZone?: string;
  /** Add a sampling aggregator derived from the panel interval when the query has none. */
  autoSample?: boolean;
  autoSampleAggregator?: AutoSampleAggregator;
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
  /** IANA time zone used when a query has none (alerting, other backend-only queries). */
  defaultTimeZone?: string;
  /** Grafana's standard TLS keys, handled by the SDK HTTP client options. */
  tlsAuth?: boolean;
  tlsAuthWithCACert?: boolean;
  tlsSkipVerify?: boolean;
  serverName?: string;
  enableSecureSocksProxy?: boolean;
  timeoutSeconds?: number;
}

export interface KairoxSecureJsonData {
  apiKey?: string;
  basicAuthPassword?: string;
  tlsCACert?: string;
  tlsClientCert?: string;
  tlsClientKey?: string;
}

/** Response of the backend `tags` resource: tag name -> values for one metric. */
export interface KairoxScopedTagsResponse {
  tags: Record<string, string[]>;
}

/** Response of the backend metadata resources (metrics, tagnames, tagvalues). */
export interface KairoxListResponse {
  results: string[];
}

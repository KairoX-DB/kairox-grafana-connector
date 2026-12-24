import React, { useCallback, useEffect, useId, useMemo, useRef, useState } from 'react';
import { css } from '@emotion/css';
import { GrafanaTheme2, QueryEditorProps, SelectableValue } from '@grafana/data';
import {
  Alert,
  AsyncSelect,
  Button,
  Checkbox,
  IconButton,
  InlineField,
  InlineFieldRow,
  Input,
  MultiSelect,
  RadioButtonGroup,
  Select,
  Stack,
  Switch,
  useStyles2,
} from '@grafana/ui';

import { DataSource } from '../datasource';
import {
  AGGREGATORS,
  DEFAULT_SAMPLING_UNIT,
  FILTER_OPS,
  SAMPLING_UNITS,
  getAggregatorDef,
  hasSamplingWindow,
  isValidLimit,
  joinTagValues,
  newAggregator,
  parseTagValues,
  validateQuery,
} from '../query';
import {
  ACROSS_AGGREGATORS,
  AUTO_SAMPLE_AGGREGATORS,
  AcrossAggregator,
  AutoSampleAggregator,
  FilterOp,
  KairoxAggregator,
  KairoxDataSourceOptions,
  KairoxQuery,
  KairoxTagFilter,
  SamplingUnit,
} from '../types';
import { extractErrorMessage } from '../utils';

type Props = QueryEditorProps<DataSource, KairoxQuery, KairoxDataSourceOptions>;

/** Width of the labels in the first column. */
const LABEL_WIDTH = 16;

const AGGREGATOR_OPTIONS: Array<SelectableValue<string>> = AGGREGATORS.map((aggregator) => ({
  label: aggregator.label,
  value: aggregator.name,
  description: aggregator.description,
}));

const ORDER_OPTIONS: Array<SelectableValue<'' | 'asc' | 'desc'>> = [
  { label: 'Default (ascending)', value: '' },
  { label: 'Ascending', value: 'asc' },
  { label: 'Descending', value: 'desc' },
];

const TRIM_OPTIONS: Array<SelectableValue<NonNullable<KairoxAggregator['trim']>>> = [
  { label: 'Both endpoints', value: 'both' },
  { label: 'First point', value: 'first' },
  { label: 'Last point', value: 'last' },
];

const INTERPOLATION_OPTIONS: Array<SelectableValue<NonNullable<KairoxAggregator['interpolation']>>> = [
  { label: 'Linear', value: 'linear' },
  { label: 'Step (hold previous value)', value: 'step' },
];

const AUTO_SAMPLE_OPTIONS: Array<SelectableValue<AutoSampleAggregator>> = AUTO_SAMPLE_AGGREGATORS.map((name) => ({
  label: name,
  value: name,
}));

const ACROSS_LABELS: Record<AcrossAggregator, string> = {
  avg: 'Average',
  min: 'Minimum',
  max: 'Maximum',
  sum: 'Sum',
  count: 'Count',
};

const ACROSS_OPTIONS: Array<SelectableValue<AcrossAggregator>> = ACROSS_AGGREGATORS.map((name) => ({
  label: ACROSS_LABELS[name],
  value: name,
}));

/** Wait this long after the metric changes before loading its tags. */
const SCOPED_TAGS_DEBOUNCE_MS = 300;

const getStyles = (theme: GrafanaTheme2) => ({
  container: css({
    maxWidth: '1040px',
  }),
  // Lets the rows inside wrap instead of growing past the editor.
  shrinkableField: css({
    '& > div:last-child': { flex: '1 1 0', minWidth: 0 },
  }),
  errorList: css({
    margin: 0,
    paddingLeft: theme.spacing(2),
  }),
  aggregator: css({
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.default,
    padding: theme.spacing(1),
    background: theme.colors.background.secondary,
  }),
  hint: css({
    color: theme.colors.text.secondary,
    fontSize: theme.typography.bodySmall.fontSize,
    lineHeight: theme.typography.bodySmall.lineHeight,
  }),
});

function parseNumberInput(raw: string): number | undefined {
  const trimmed = raw.trim();
  if (trimmed === '') {
    return undefined;
  }
  const value = Number(trimmed);
  return Number.isFinite(value) ? value : undefined;
}

export function QueryEditor({ datasource, query, onChange, onRunQuery, range }: Props) {
  const styles = useStyles2(getStyles);
  const idPrefix = useId();
  const fieldId = (name: string) => `kairox-${idPrefix}-${name}`;

  const [loadError, setLoadError] = useState<string | undefined>();
  const [tagNames, setTagNames] = useState<string[]>([]);
  const [tagValues, setTagValues] = useState<string[]>([]);
  // Tags seen on a metric; ignored unless it is for the metric now selected.
  const [scoped, setScoped] = useState<{ metric: string; tags: Record<string, string[]> } | undefined>();

  // Read the time range when the metric changes without refetching on every range change.
  const rangeRef = useRef(range);
  useEffect(() => {
    rangeRef.current = range;
  }, [range]);

  const reportLoadError = useCallback((error: unknown) => {
    setLoadError((current) => current ?? extractErrorMessage(error));
  }, []);

  useEffect(() => {
    let cancelled = false;

    Promise.allSettled([datasource.listTagNames(), datasource.listTagValues()]).then(([names, values]) => {
      if (cancelled) {
        return;
      }
      if (names.status === 'fulfilled') {
        setTagNames(names.value);
      } else {
        reportLoadError(names.reason);
      }
      if (values.status === 'fulfilled') {
        setTagValues(values.value);
      } else {
        reportLoadError(values.reason);
      }
    });

    return () => {
      cancelled = true;
    };
  }, [datasource, reportLoadError]);

  const metricName = query.metric?.trim() ?? '';

  const scopedTags = scoped && scoped.metric === metricName ? scoped.tags : undefined;

  useEffect(() => {
    // Template variables are not resolved here, so the metric is unknown.
    if (!metricName || metricName.includes('$') || metricName.includes('[[')) {
      return;
    }

    let cancelled = false;
    const timer = setTimeout(() => {
      const current = rangeRef.current;
      const window = current ? { from: current.from.valueOf(), to: current.to.valueOf() } : undefined;
      datasource
        .listMetricTags(metricName, window)
        .then((tags) => {
          if (!cancelled) {
            setScoped({ metric: metricName, tags });
          }
        })
        .catch(() => {
          if (!cancelled) {
            setScoped(undefined);
          }
        });
    }, SCOPED_TAGS_DEBOUNCE_MS);

    return () => {
      cancelled = true;
      clearTimeout(timer);
    };
  }, [datasource, metricName]);

  const loadMetricOptions = useCallback(
    async (input: string): Promise<Array<SelectableValue<string>>> => {
      try {
        const metrics = await datasource.listMetricNames(input);
        if (metrics.length > 0) {
          setLoadError(undefined);
        }
        return metrics.map((metric) => ({ label: metric, value: metric }));
      } catch (error) {
        reportLoadError(error);
        return [];
      }
    },
    [datasource, reportLoadError]
  );

  const tagNameOptions = useMemo<Array<SelectableValue<string>>>(
    () => (scopedTags ? Object.keys(scopedTags) : tagNames).map((name) => ({ label: name, value: name })),
    [scopedTags, tagNames]
  );

  // With a metric selected, only the values of the chosen tag key are suggested.
  const tagValueOptionsFor = (key: string | undefined): Array<SelectableValue<string>> => {
    const values = scopedTags ? scopedTags[key?.trim() ?? ''] ?? [] : tagValues;
    return values.map((value) => ({ label: value, value }));
  };

  const validationErrors = useMemo(() => validateQuery(query), [query]);
  const tags = query.tags ?? [];
  const aggregators = query.aggregators ?? [];

  const updateQuery = (patch: Partial<KairoxQuery>, runQuery = false) => {
    onChange({ ...query, ...patch });
    if (runQuery) {
      onRunQuery();
    }
  };

  const updateTag = (index: number, patch: Partial<KairoxTagFilter>, runQuery = false) => {
    const next = tags.map((tag, i) => (i === index ? { ...tag, ...patch } : tag));
    updateQuery({ tags: next }, runQuery);
  };

  const addTag = () => {
    updateQuery({ tags: [...tags, { key: '', values: '' }] });
  };

  const removeTag = (index: number) => {
    updateQuery({ tags: tags.filter((_, i) => i !== index) }, true);
  };

  const updateAggregator = (index: number, patch: Partial<KairoxAggregator>, runQuery = false) => {
    const next = aggregators.map((aggregator, i) => (i === index ? { ...aggregator, ...patch } : aggregator));
    updateQuery({ aggregators: next }, runQuery);
  };

  const replaceAggregator = (index: number, aggregator: KairoxAggregator) => {
    updateQuery({ aggregators: aggregators.map((item, i) => (i === index ? aggregator : item)) }, true);
  };

  const addAggregator = () => {
    updateQuery({ aggregators: [...aggregators, newAggregator('avg')] }, true);
  };

  const removeAggregator = (index: number) => {
    updateQuery({ aggregators: aggregators.filter((_, i) => i !== index) }, true);
  };

  const renderAggregatorParam = (aggregator: KairoxAggregator, index: number, param: string) => {
    switch (param) {
      case 'sampling':
        return (
          <InlineField
            key={param}
            htmlFor={fieldId(`aggregator-${index}-sampling-value`)}
            label="Sampling"
            labelWidth={12}
            tooltip="Bucket width and time unit."
          >
            <Stack direction="row" gap={0.5} alignItems="center">
              <Input
                id={fieldId(`aggregator-${index}-sampling-value`)}
                type="number"
                min={1}
                step={1}
                width={8}
                value={aggregator.samplingValue ?? ''}
                invalid={
                  aggregator.samplingValue !== undefined &&
                  (!Number.isInteger(aggregator.samplingValue) || aggregator.samplingValue < 1)
                }
                onChange={(event) =>
                  updateAggregator(index, { samplingValue: parseNumberInput(event.currentTarget.value) })
                }
              />
              <Select<SamplingUnit>
                inputId={fieldId(`aggregator-${index}-sampling-unit`)}
                options={SAMPLING_UNITS}
                value={aggregator.samplingUnit ?? DEFAULT_SAMPLING_UNIT}
                width={14}
                onChange={(option) => {
                  if (option.value) {
                    updateAggregator(index, { samplingUnit: option.value });
                  }
                }}
              />
            </Stack>
          </InlineField>
        );

      case 'alignStartTime':
        return (
          <Checkbox
            key={param}
            label="Align start"
            value={Boolean(aggregator.alignStartTime)}
            onChange={(event) =>
              updateAggregator(
                index,
                event.currentTarget.checked
                  ? { alignStartTime: true, alignEndTime: false }
                  : { alignStartTime: false }
              )
            }
          />
        );

      case 'alignSampling':
        return (
          <Checkbox
            key={param}
            label="Align sampling"
            value={Boolean(aggregator.alignSampling)}
            onChange={(event) => updateAggregator(index, { alignSampling: event.currentTarget.checked })}
          />
        );

      case 'alignEndTime':
        return (
          <Checkbox
            key={param}
            label="Align end"
            value={Boolean(aggregator.alignEndTime)}
            onChange={(event) =>
              updateAggregator(
                index,
                event.currentTarget.checked
                  ? { alignEndTime: true, alignStartTime: false }
                  : { alignEndTime: false }
              )
            }
          />
        );

      case 'percentile':
        return (
          <InlineField
            key={param}
            htmlFor={fieldId(`aggregator-${index}-percentile`)}
            label="Percentile"
            labelWidth={12}
            tooltip="Between 0 (exclusive) and 1 (inclusive), for example 0.95."
          >
            <Input
              id={fieldId(`aggregator-${index}-percentile`)}
              type="number"
              min={0.01}
              max={1}
              step={0.01}
              width={10}
              value={aggregator.percentile ?? ''}
              invalid={
                aggregator.percentile === undefined || aggregator.percentile <= 0 || aggregator.percentile > 1
              }
              onChange={(event) =>
                updateAggregator(index, { percentile: parseNumberInput(event.currentTarget.value) })
              }
            />
          </InlineField>
        );

      case 'unit':
        return (
          <InlineField
            key={param}
            htmlFor={fieldId(`aggregator-${index}-unit`)}
            label="Result unit"
            labelWidth={12}
            tooltip="Time unit of the computed result."
          >
            <Select<SamplingUnit>
              inputId={fieldId(`aggregator-${index}-unit`)}
              options={SAMPLING_UNITS}
              value={aggregator.unit ?? 'seconds'}
              width={14}
              onChange={(option) => {
                if (option.value) {
                  updateAggregator(index, { unit: option.value });
                }
              }}
            />
          </InlineField>
        );

      case 'factor':
        return (
          <InlineField
            key={param}
            htmlFor={fieldId(`aggregator-${index}-factor`)}
            label="Factor"
            labelWidth={10}
            tooltip="Each value is multiplied by this factor."
          >
            <Input
              id={fieldId(`aggregator-${index}-factor`)}
              type="number"
              step="any"
              width={10}
              value={aggregator.factor ?? ''}
              invalid={aggregator.name === 'scale' && aggregator.factor === undefined}
              onChange={(event) => updateAggregator(index, { factor: parseNumberInput(event.currentTarget.value) })}
            />
          </InlineField>
        );

      case 'divisor':
        return (
          <InlineField
            key={param}
            htmlFor={fieldId(`aggregator-${index}-divisor`)}
            label="Divisor"
            labelWidth={10}
            tooltip="Each value is divided by this number."
          >
            <Input
              id={fieldId(`aggregator-${index}-divisor`)}
              type="number"
              step="any"
              width={10}
              value={aggregator.divisor ?? ''}
              invalid={aggregator.divisor === undefined || aggregator.divisor === 0}
              onChange={(event) => updateAggregator(index, { divisor: parseNumberInput(event.currentTarget.value) })}
            />
          </InlineField>
        );

      case 'size':
        return (
          <InlineField
            key={param}
            htmlFor={fieldId(`aggregator-${index}-size`)}
            label="Size"
            labelWidth={8}
            tooltip="Number of points in the moving average window."
          >
            <Input
              id={fieldId(`aggregator-${index}-size`)}
              type="number"
              min={1}
              step={1}
              width={8}
              value={aggregator.size ?? ''}
              invalid={aggregator.size === undefined || !Number.isInteger(aggregator.size) || aggregator.size < 1}
              onChange={(event) => updateAggregator(index, { size: parseNumberInput(event.currentTarget.value) })}
            />
          </InlineField>
        );

      case 'trim':
        return (
          <InlineField
            key={param}
            htmlFor={fieldId(`aggregator-${index}-trim`)}
            label="Trim"
            labelWidth={8}
            tooltip="Which endpoints of the series to drop."
          >
            <Select<NonNullable<KairoxAggregator['trim']>>
              inputId={fieldId(`aggregator-${index}-trim`)}
              options={TRIM_OPTIONS}
              value={aggregator.trim ?? 'both'}
              width={14}
              onChange={(option) => {
                if (option.value) {
                  updateAggregator(index, { trim: option.value });
                }
              }}
            />
          </InlineField>
        );

      case 'trimEnds':
        return (
          <Checkbox
            key={param}
            label="Skip ends"
            description="No nulls before the first point or after the last one"
            value={Boolean(aggregator.trimEnds)}
            onChange={(event) => updateAggregator(index, { trimEnds: event.currentTarget.checked })}
          />
        );

      case 'filterOp':
        return (
          <InlineField
            key={param}
            htmlFor={fieldId(`aggregator-${index}-filter-op`)}
            label="Condition"
            labelWidth={12}
            tooltip="Comparison applied to each value."
          >
            <Select<FilterOp>
              inputId={fieldId(`aggregator-${index}-filter-op`)}
              options={FILTER_OPS}
              value={aggregator.filterOp ?? 'gt'}
              width={14}
              onChange={(option) => {
                if (option.value) {
                  updateAggregator(index, { filterOp: option.value });
                }
              }}
            />
          </InlineField>
        );

      case 'threshold':
        return (
          <InlineField
            key={param}
            htmlFor={fieldId(`aggregator-${index}-threshold`)}
            label="Threshold"
            labelWidth={12}
            tooltip="Values are compared with this number."
          >
            <Input
              id={fieldId(`aggregator-${index}-threshold`)}
              type="number"
              step="any"
              width={10}
              value={aggregator.threshold ?? ''}
              invalid={aggregator.threshold === undefined}
              onChange={(event) =>
                updateAggregator(index, { threshold: parseNumberInput(event.currentTarget.value) })
              }
            />
          </InlineField>
        );

      case 'interpolation':
        return (
          <InlineField
            key={param}
            htmlFor={fieldId(`aggregator-${index}-interpolation`)}
            label="Interpolation"
            labelWidth={12}
            tooltip="How values between points are estimated."
          >
            <Select<NonNullable<KairoxAggregator['interpolation']>>
              inputId={fieldId(`aggregator-${index}-interpolation`)}
              options={INTERPOLATION_OPTIONS}
              value={aggregator.interpolation ?? 'linear'}
              width={24}
              onChange={(option) => {
                if (option.value) {
                  updateAggregator(index, { interpolation: option.value });
                }
              }}
            />
          </InlineField>
        );

      case 'state':
        return (
          <InlineField
            key={param}
            htmlFor={fieldId(`aggregator-${index}-state`)}
            label="State"
            labelWidth={10}
            tooltip="The value to time: a number, true/false, or text such as RUNNING."
          >
            <Input
              id={fieldId(`aggregator-${index}-state`)}
              type="text"
              width={20}
              placeholder="e.g. 1, true or RUNNING"
              value={aggregator.state ?? ''}
              invalid={!aggregator.state?.trim()}
              onChange={(event) => updateAggregator(index, { state: event.currentTarget.value })}
            />
          </InlineField>
        );

      default:
        return null;
    }
  };

  return (
    <Stack direction="column" gap={1}>
      {validationErrors.length > 0 && (
        <Alert severity="warning" title="Check the query">
          <ul className={styles.errorList}>
            {validationErrors.map((error) => (
              <li key={error}>{error}</li>
            ))}
          </ul>
        </Alert>
      )}

      {loadError && (
        <Alert severity="warning" title="Could not load KairoX metadata">
          {loadError}. You can still type metric and tag names manually, or check the data source settings.
        </Alert>
      )}

      <div className={styles.container}>
        <InlineFieldRow>
          <InlineField
            label="Metric"
            labelWidth={LABEL_WIDTH}
            htmlFor={fieldId('metric')}
            grow
            tooltip="KairoX metric name. Type to search; custom names and template variables are allowed."
            required
          >
            <AsyncSelect<string>
              inputId={fieldId('metric')}
              aria-label="Metric"
              loadOptions={loadMetricOptions}
              defaultOptions
              allowCustomValue
              isClearable
              width={50}
              placeholder="Select or type a metric"
              value={query.metric ? { label: query.metric, value: query.metric } : null}
              onChange={(option) => updateQuery({ metric: option?.value ?? '' }, true)}
            />
          </InlineField>

          <InlineField
            label="Group by"
            labelWidth={LABEL_WIDTH}
            htmlFor={fieldId('group-by')}
            grow
            tooltip="Split the result into one series per value of these tags."
          >
            <MultiSelect<string>
              inputId={fieldId('group-by')}
              aria-label="Group by"
              options={tagNameOptions}
              value={(query.groupBy ?? []).map((tag) => ({ label: tag, value: tag }))}
              allowCustomValue
              isClearable
              width={50}
              placeholder="Tag names"
              onChange={(items) =>
                updateQuery(
                  { groupBy: items.map((item) => item.value ?? '').filter((value) => value !== '') },
                  true
                )
              }
            />
          </InlineField>
        </InlineFieldRow>

        <InlineField
          className={styles.shrinkableField}
          label="Tags"
          labelWidth={LABEL_WIDTH}
          grow
          tooltip="Only series whose tag matches every filter are queried. Separate multiple values with commas."
        >
          <Stack direction="column" gap={1}>
            {tags.map((tag, index) => (
              <Stack key={index} direction="row" gap={1} alignItems="center" wrap="wrap">
                <Select<string>
                  aria-label={`Tag name ${index + 1}`}
                  inputId={fieldId(`tag-${index}-key`)}
                  options={tagNameOptions}
                  value={tag.key ? { label: tag.key, value: tag.key } : null}
                  allowCustomValue
                  isClearable
                  width={20}
                  placeholder="Tag name"
                  invalid={(tag.key?.trim() ?? '') === '' && parseTagValues(tag.values ?? '').length > 0}
                  onChange={(option) => updateTag(index, { key: option?.value ?? '' }, true)}
                />
                <MultiSelect<string>
                  aria-label={`Tag values ${index + 1}`}
                  inputId={fieldId(`tag-${index}-values`)}
                  options={tagValueOptionsFor(tag.key)}
                  value={parseTagValues(tag.values ?? '').map((value) => ({ label: value, value }))}
                  allowCustomValue
                  isClearable
                  width={32}
                  placeholder="Any value (or type values)"
                  invalid={(tag.key?.trim() ?? '') !== '' && parseTagValues(tag.values ?? '').length === 0}
                  onChange={(items) =>
                    updateTag(index, { values: joinTagValues(items.map((item) => item.value ?? '')) }, true)
                  }
                />
                <IconButton name="trash-alt" tooltip="Remove tag filter" onClick={() => removeTag(index)} />
              </Stack>
            ))}
            <div>
              <Button variant="secondary" size="sm" icon="plus" onClick={addTag} aria-label="Add tag filter">
                Add tag filter
              </Button>
            </div>
          </Stack>
        </InlineField>

        <InlineField
          className={styles.shrinkableField}
          label="Aggregators"
          labelWidth={LABEL_WIDTH}
          grow
          tooltip="Aggregators run in order from top to bottom on the KairoX server."
        >
          <Stack direction="column" gap={1}>
            {aggregators.map((aggregator, index) => {
              const definition = getAggregatorDef(aggregator.name);
              return (
                <div key={index} className={styles.aggregator}>
                  <Stack direction="row" gap={1} alignItems="center" wrap="wrap">
                    <Select<string>
                      aria-label={`Aggregator ${index + 1}`}
                      inputId={fieldId(`aggregator-${index}-name`)}
                      options={AGGREGATOR_OPTIONS}
                      value={{
                        label: definition?.label ?? aggregator.name,
                        value: aggregator.name,
                        description: definition?.description,
                      }}
                      width={28}
                      onChange={(option) => {
                        if (option.value) {
                          replaceAggregator(index, newAggregator(option.value));
                        }
                      }}
                    />
                    <IconButton
                      name="trash-alt"
                      tooltip="Remove aggregator"
                      onClick={() => removeAggregator(index)}
                    />
                    <Stack direction="row" gap={1} alignItems="center" wrap="wrap">
                      {(definition?.params ?? []).map((param) => renderAggregatorParam(aggregator, index, param))}
                    </Stack>
                  </Stack>
                </div>
              );
            })}
            <div>
              <Button variant="secondary" size="sm" icon="plus" onClick={addAggregator} aria-label="Add aggregator">
                Add aggregator
              </Button>
            </div>
          </Stack>
        </InlineField>

        <InlineField
          label="Across series"
          labelWidth={LABEL_WIDTH}
          htmlFor={fieldId('across-series')}
          tooltip="Run the aggregators on each series on its own, then combine the series of a group per time bucket. For example, Average then Sum adds up the average of every tank. Pick several to get one line for each. Leave empty to mix the readings of all series before aggregating. Needs a KairoX version newer than 1.0.4."
        >
          <MultiSelect<AcrossAggregator>
            inputId={fieldId('across-series')}
            aria-label="Across series"
            options={ACROSS_OPTIONS}
            value={query.acrossSeries ?? []}
            isClearable
            width={50}
            placeholder="Off: readings of all series are mixed"
            onChange={(items) =>
              updateQuery({ acrossSeries: items.flatMap((item) => (item.value ? [item.value] : [])) }, true)
            }
          />
        </InlineField>

        <InlineFieldRow>
          <InlineField
            label="Alias"
            labelWidth={LABEL_WIDTH}
            htmlFor={fieldId('alias')}
            grow
            tooltip="Legend name. Use {{tag}} for a label value, {{metric}} for the metric name and {{across_series}} for the Across series function. Template variables like $host also work."
          >
            <Input
              id={fieldId('alias')}
              type="text"
              width={40}
              placeholder='e.g. CPU {{host}}'
              value={query.alias ?? ''}
              onChange={(event) => updateQuery({ alias: event.currentTarget.value })}
            />
          </InlineField>

          <InlineField label="Order" labelWidth={10} htmlFor={fieldId('order')} tooltip="Sort points by time.">
            <Select<'' | 'asc' | 'desc'>
              inputId={fieldId('order')}
              options={ORDER_OPTIONS}
              value={query.order ?? ''}
              width={20}
              onChange={(option) => updateQuery({ order: option.value ?? '' }, true)}
            />
          </InlineField>

          <InlineField
            label="Limit"
            labelWidth={8}
            htmlFor={fieldId('limit')}
            tooltip="Return at most this many points per series (a whole number, 0 or more). Leave empty for no limit."
          >
            <Input
              id={fieldId('limit')}
              type="number"
              min={0}
              step={1}
              width={8}
              placeholder="none"
              invalid={!isValidLimit(query.limit)}
              value={query.limit ?? ''}
              onChange={(event) => updateQuery({ limit: parseNumberInput(event.currentTarget.value) })}
            />
          </InlineField>
        </InlineFieldRow>

        <InlineFieldRow>
          <InlineField
            label="Time zone"
            labelWidth={LABEL_WIDTH}
            htmlFor={fieldId('time-zone')}
            tooltip="IANA time zone used for day/week/month alignment, for example Asia/Kolkata. Leave empty to use the dashboard time zone."
          >
            <Input
              id={fieldId('time-zone')}
              type="text"
              width={24}
              placeholder="Dashboard time zone"
              value={query.timeZone ?? ''}
              onChange={(event) => updateQuery({ timeZone: event.currentTarget.value })}
              onBlur={() => onRunQuery()}
            />
          </InlineField>

          <InlineField
            label="Auto sample"
            labelWidth={LABEL_WIDTH}
            htmlFor={fieldId('auto-sample')}
            tooltip="Add a sampling aggregator sized from the panel interval and max data points. Only applies when the query has no sampling aggregator. Off by default (raw points)."
          >
            <Switch
              id={fieldId('auto-sample')}
              value={Boolean(query.autoSample)}
              onChange={(event) => updateQuery({ autoSample: event.currentTarget.checked }, true)}
            />
          </InlineField>

          {query.autoSample && (
            <InlineField
              label="Auto sample function"
              labelWidth={24}
              tooltip="Aggregator applied to each automatic sampling window."
            >
              <RadioButtonGroup<AutoSampleAggregator>
                size="sm"
                options={AUTO_SAMPLE_OPTIONS}
                value={query.autoSampleAggregator ?? 'avg'}
                onChange={(value) => updateQuery({ autoSampleAggregator: value }, true)}
              />
            </InlineField>
          )}
        </InlineFieldRow>
        {query.autoSample && aggregators.some(hasSamplingWindow) && (
          <div className={styles.hint}>
            Auto sample is ignored because this query already has a sampling aggregator.
          </div>
        )}

        <div className={styles.hint}>
          Template variables such as <code>$host</code> work in the metric, tag names, tag values, group by and alias.
          Aggregator parameters and the limit accept numbers only. Align start and Align end are mutually exclusive. KairoX always aligns buckets to the start of the day, week, month or year, so Align sampling does not change the result.
        </div>
      </div>
    </Stack>
  );
}

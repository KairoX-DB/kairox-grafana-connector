import React from 'react';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { createTheme, ThemeContext } from '@grafana/data';

import { DataSource } from '../datasource';
import { newAggregator } from '../query';
import { KairoxQuery } from '../types';
import { QueryEditor } from './QueryEditor';

type MockDataSource = {
  listMetricNames: jest.Mock;
  listTagNames: jest.Mock;
  listTagValues: jest.Mock;
  listMetricTags: jest.Mock;
};

function setup(query: Partial<KairoxQuery> = {}, overrides: Partial<MockDataSource> = {}, range?: unknown) {
  const datasource: MockDataSource = {
    listMetricNames: jest.fn().mockResolvedValue(['plant.cpu.usage', 'plant.memory.used']),
    listTagNames: jest.fn().mockResolvedValue(['host', 'env']),
    listTagValues: jest.fn().mockResolvedValue(['web-01', 'web-02']),
    listMetricTags: jest.fn().mockResolvedValue({ host: ['h1', 'h2'], dc: ['east'] }),
    ...overrides,
  };
  const onChange = jest.fn();
  const onRunQuery = jest.fn();
  const fullQuery: KairoxQuery = { refId: 'A', metric: '', ...query };

  const view = render(
    <ThemeContext.Provider value={createTheme()}>
      <QueryEditor
        datasource={datasource as unknown as DataSource}
        query={fullQuery}
        onChange={onChange}
        onRunQuery={onRunQuery}
        range={range as never}
      />
    </ThemeContext.Provider>
  );

  return { ...view, datasource, onChange, onRunQuery };
}

function lastChange(onChange: jest.Mock): KairoxQuery {
  return onChange.mock.calls[onChange.mock.calls.length - 1][0] as KairoxQuery;
}

describe('QueryEditor', () => {
  it('renders the query fields and loads tag metadata', async () => {
    const { datasource } = setup({ metric: 'plant.cpu.usage' });

    expect(screen.getByLabelText('Metric')).toBeInTheDocument();
    expect(screen.getByLabelText('Group by')).toBeInTheDocument();
    expect(screen.getByLabelText('Alias')).toBeInTheDocument();
    expect(screen.getByLabelText('Limit')).toBeInTheDocument();
    expect(screen.getByLabelText('Order')).toBeInTheDocument();

    await waitFor(() => {
      expect(datasource.listTagNames).toHaveBeenCalledTimes(1);
      expect(datasource.listTagValues).toHaveBeenCalledTimes(1);
    });
  });

  it('updates alias, limit and tag filters', async () => {
    const { onChange, onRunQuery } = setup();

    fireEvent.change(screen.getByLabelText('Alias'), { target: { value: 'CPU {{host}}' } });
    expect(lastChange(onChange).alias).toBe('CPU {{host}}');

    fireEvent.change(screen.getByLabelText('Limit'), { target: { value: '50' } });
    expect(lastChange(onChange).limit).toBe(50);

    fireEvent.click(screen.getByRole('button', { name: 'Add tag filter' }));
    expect(lastChange(onChange).tags).toEqual([{ key: '', values: '' }]);
    expect(onRunQuery).not.toHaveBeenCalled();
  });

  it('removes a tag filter and reruns the query', () => {
    const { onChange, onRunQuery } = setup({
      metric: 'plant.cpu.usage',
      tags: [{ key: 'host', values: 'web-01' }],
    });

    fireEvent.click(screen.getByRole('button', { name: 'Remove tag filter' }));

    expect(lastChange(onChange).tags).toEqual([]);
    expect(onRunQuery).toHaveBeenCalledTimes(1);
  });

  it('adds and removes aggregators', () => {
    const { onChange, onRunQuery } = setup({ metric: 'plant.cpu.usage' });

    fireEvent.click(screen.getByRole('button', { name: 'Add aggregator' }));
    expect(lastChange(onChange).aggregators).toEqual([
      { name: 'avg', samplingValue: 1, samplingUnit: 'minutes', alignStartTime: true },
    ]);
    expect(onRunQuery).toHaveBeenCalledTimes(1);

    const withAggregator = setup({
      metric: 'plant.cpu.usage',
      aggregators: [newAggregator('div')],
    });
    fireEvent.click(screen.getByRole('button', { name: 'Remove aggregator' }));
    expect(lastChange(withAggregator.onChange).aggregators).toEqual([]);
    expect(withAggregator.onRunQuery).toHaveBeenCalledTimes(1);
  });

  it('renders and edits aggregator parameters', () => {
    const { onChange } = setup({
      metric: 'plant.pump.running',
      aggregators: [
        {
          name: 'duration_in_state',
          samplingValue: 5,
          samplingUnit: 'minutes',
          state: '1',
          unit: 'milliseconds',
        },
      ],
    });

    expect(screen.getByLabelText('Sampling')).toHaveValue(5);
    expect(screen.getByLabelText('State')).toHaveValue('1');
    expect(screen.getByLabelText('Result unit')).toBeInTheDocument();

    fireEvent.change(screen.getByLabelText('State'), { target: { value: 'RUNNING' } });
    expect(lastChange(onChange).aggregators?.[0].state).toBe('RUNNING');

    fireEvent.change(screen.getByLabelText('Sampling'), { target: { value: '10' } });
    expect(lastChange(onChange).aggregators?.[0].samplingValue).toBe(10);
  });

  it('toggles align start time on range aggregators', () => {
    const { onChange } = setup({ metric: 'plant.cpu.usage', aggregators: [newAggregator('avg')] });

    fireEvent.click(screen.getByLabelText('Align start'));
    expect(lastChange(onChange).aggregators?.[0].alignStartTime).toBe(false);
  });

  it('shows client-side validation warnings', () => {
    setup({
      metric: 'plant.cpu.usage',
      tags: [{ key: 'host', values: ' , ' }],
      aggregators: [{ name: 'div', divisor: 0 }],
    });

    expect(screen.getByText('Check the query')).toBeInTheDocument();
    expect(screen.getByText('Tag filter "host" needs at least one value.')).toBeInTheDocument();
    expect(screen.getByText('Aggregator 1 (div): divisor must not be zero.')).toBeInTheDocument();
  });

  it('shows a warning when metadata cannot be loaded', async () => {
    setup(
      { metric: 'plant.cpu.usage' },
      {
        listTagNames: jest.fn().mockRejectedValue(new Error('Forbidden')),
        listTagValues: jest.fn().mockRejectedValue(new Error('Forbidden')),
      }
    );

    expect(await screen.findByText('Could not load KairoX metadata')).toBeInTheDocument();
    expect(await screen.findByText(/Forbidden/)).toBeInTheDocument();
  });

  it('toggles align options so start and end are never both set', () => {
    const { onChange } = setup({
      metric: 'cpu',
      aggregators: [{ ...newAggregator('avg'), alignStartTime: true }],
    });

    fireEvent.click(screen.getByLabelText('Align end'));
    expect(lastChange(onChange).aggregators?.[0]).toMatchObject({ alignEndTime: true, alignStartTime: false });

    fireEvent.click(screen.getByLabelText('Align sampling'));
    expect(lastChange(onChange).aggregators?.[0].alignSampling).toBe(true);
  });

  it('sets the time zone and auto sample options', () => {
    const { onChange } = setup({ metric: 'cpu' });

    fireEvent.change(screen.getByLabelText('Time zone'), { target: { value: 'Asia/Kolkata' } });
    expect(lastChange(onChange).timeZone).toBe('Asia/Kolkata');

    expect(screen.queryByText('Auto sample function')).not.toBeInTheDocument();
    fireEvent.click(screen.getByLabelText('Auto sample'));
    expect(lastChange(onChange).autoSample).toBe(true);
  });

  it('shows the auto sample function and a note when a sampling aggregator exists', () => {
    setup({ metric: 'cpu', autoSample: true, aggregators: [newAggregator('avg')] });

    expect(screen.getByText('Auto sample function')).toBeInTheDocument();
    expect(screen.getByText(/already has a sampling aggregator/)).toBeInTheDocument();
  });

  it('shows the auto sample note for non-range aggregators that carry a sampling window', () => {
    setup({ metric: 'cpu', autoSample: true, aggregators: [newAggregator('gaps')] });

    expect(screen.getByText(/already has a sampling aggregator/)).toBeInTheDocument();
  });

  it('hides the auto sample note when no aggregator has a sampling window', () => {
    setup({ metric: 'cpu', autoSample: true, aggregators: [newAggregator('scale')] });

    expect(screen.queryByText(/already has a sampling aggregator/)).not.toBeInTheDocument();
  });

  it('changes the auto sample aggregator', () => {
    const { onChange, onRunQuery } = setup({ metric: 'cpu', autoSample: true });

    fireEvent.click(screen.getByLabelText('max'));
    expect(lastChange(onChange).autoSampleAggregator).toBe('max');
    expect(onRunQuery).toHaveBeenCalled();
  });

  it('flags an invalid limit', () => {
    setup({ metric: 'cpu', limit: 1.5 });

    expect(screen.getByText('Limit must be a whole number of 0 or more.')).toBeInTheDocument();
  });

  it('loads tags scoped to the metric with the dashboard time range', async () => {
    const range = { from: { valueOf: () => 1000 }, to: { valueOf: () => 2000 } };
    const { datasource } = setup({ metric: 'cpu' }, {}, range);

    await waitFor(() => expect(datasource.listMetricTags).toHaveBeenCalledTimes(1));
    expect(datasource.listMetricTags).toHaveBeenCalledWith('cpu', { from: 1000, to: 2000 });
  });

  it('does not load scoped tags without a metric or for template variables', async () => {
    const empty = setup({ metric: '' });
    const variable = setup({ metric: '$metric' });

    await new Promise((resolve) => setTimeout(resolve, 450));
    expect(empty.datasource.listMetricTags).not.toHaveBeenCalled();
    expect(variable.datasource.listMetricTags).not.toHaveBeenCalled();
  });

  it('falls back to the global tag lists when the scoped request fails', async () => {
    const { datasource } = setup(
      { metric: 'cpu', tags: [{ key: 'host', values: '' }] },
      { listMetricTags: jest.fn().mockRejectedValue(new Error('boom')) }
    );

    await waitFor(() => expect(datasource.listMetricTags).toHaveBeenCalled());
    expect(screen.queryByText(/Could not load KairoX metadata/)).not.toBeInTheDocument();
    fireEvent.focus(screen.getByLabelText('Tag values 1'));
    fireEvent.keyDown(screen.getByLabelText('Tag values 1'), { key: 'ArrowDown' });
    expect(await screen.findByText('web-01')).toBeInTheDocument();
  });

  it('suggests only the selected tag key values when scoped', async () => {
    const { datasource } = setup({ metric: 'cpu', tags: [{ key: 'host', values: '' }] });

    await waitFor(() => expect(datasource.listMetricTags).toHaveBeenCalled());
    await new Promise((resolve) => setTimeout(resolve, 0));
    fireEvent.focus(screen.getByLabelText('Tag values 1'));
    fireEvent.keyDown(screen.getByLabelText('Tag values 1'), { key: 'ArrowDown' });
    expect(await screen.findByText('h1')).toBeInTheDocument();
    expect(screen.queryByText('east')).not.toBeInTheDocument();
    expect(screen.queryByText('web-01')).not.toBeInTheDocument();
  });

  it('picks across series functions', () => {
    const { onChange, onRunQuery } = setup({ metric: 'cpu', aggregators: [newAggregator('avg')], acrossSeries: ['min'] });

    expect(screen.getByText('Minimum')).toBeInTheDocument();
    fireEvent.focus(screen.getByLabelText('Across series'));
    fireEvent.keyDown(screen.getByLabelText('Across series'), { key: 'ArrowDown' });
    fireEvent.click(screen.getByText('Sum'));
    expect(lastChange(onChange).acrossSeries).toEqual(['min', 'sum']);
    expect(onRunQuery).toHaveBeenCalledTimes(1);
  });

  it('sets skip ends on gaps', () => {
    const { onChange } = setup({ metric: 'cpu', aggregators: [newAggregator('gaps')] });

    fireEvent.click(screen.getByLabelText(/Skip ends/));
    expect(lastChange(onChange).aggregators?.[0].trimEnds).toBe(true);
  });
});

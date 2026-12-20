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
};

function setup(query: Partial<KairoxQuery> = {}, overrides: Partial<MockDataSource> = {}) {
  const datasource: MockDataSource = {
    listMetricNames: jest.fn().mockResolvedValue(['plant.cpu.usage', 'plant.memory.used']),
    listTagNames: jest.fn().mockResolvedValue(['host', 'env']),
    listTagValues: jest.fn().mockResolvedValue(['web-01', 'web-02']),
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
});

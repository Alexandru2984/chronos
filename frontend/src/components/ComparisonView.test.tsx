import { describe, expect, it, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { ConfirmDialog } from './ui';
import { ComparisonView } from './ComparisonView';
import type { CompareResponse } from '../api/types';

vi.mock('recharts', () => ({
  ResponsiveContainer: ({ children }: { children: React.ReactNode }) => <div>{children}</div>,
  LineChart: ({ children }: { children: React.ReactNode }) => <div>{children}</div>,
  Line: () => null,
  XAxis: () => null,
  YAxis: () => null,
  Tooltip: () => null,
  CartesianGrid: () => null,
  Legend: () => null,
}));

describe('ConfirmDialog', () => {
  it('confirms and cancels via buttons and Escape', async () => {
    const user = userEvent.setup();
    const onConfirm = vi.fn();
    const onCancel = vi.fn();
    const { rerender } = render(
      <ConfirmDialog open title="Delete universe?" message="This cannot be undone." onConfirm={onConfirm} onCancel={onCancel} />,
    );
    expect(screen.getByRole('dialog', { name: 'Delete universe?' })).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Confirm' }));
    expect(onConfirm).toHaveBeenCalledTimes(1);
    await user.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(onCancel).toHaveBeenCalledTimes(1);
    await user.keyboard('{Escape}');
    expect(onCancel).toHaveBeenCalledTimes(2);

    rerender(<ConfirmDialog open={false} title="Delete universe?" message="x" onConfirm={onConfirm} onCancel={onCancel} />);
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });
});

const sampleResult: CompareResponse = {
  compare_tick: 2,
  timelines: [
    {
      timeline_id: 't-root',
      universe_id: 'u1',
      name: 'Root',
      parent_timeline_id: null,
      fork_tick: 0,
      current_tick: 2,
      compare_tick: 2,
      at_compare_tick: {
        tick: 2,
        metrics: { population: 102, food: 0, energy: 100, materials: 120, technology: 10, stability: 510 },
        executed_events: 0,
      },
      current: {
        tick: 2,
        metrics: { population: 102, food: 0, energy: 100, materials: 120, technology: 10, stability: 510 },
        executed_events: 0,
      },
      factions: [],
    },
    {
      timeline_id: 't-child',
      universe_id: 'u1',
      name: 'Rich Branch',
      parent_timeline_id: 't-root',
      fork_tick: 1,
      current_tick: 2,
      compare_tick: 2,
      at_compare_tick: {
        tick: 2,
        metrics: { population: 112, food: 500, energy: 100, materials: 120, technology: 10, stability: 520 },
        executed_events: 1,
      },
      current: {
        tick: 2,
        metrics: { population: 112, food: 500, energy: 100, materials: 120, technology: 10, stability: 520 },
        executed_events: 1,
      },
      factions: [],
    },
  ],
  comparisons: [
    {
      baseline_timeline_id: 't-root',
      timeline_id: 't-child',
      at_compare_tick: {
        baseline_tick: 2,
        other_tick: 2,
        common_events: 0,
        metrics: {
          population: { baseline: 102, other: 112, absolute_difference: 10, percentage_difference: 9.803921568627452 },
          food: { baseline: 0, other: 500, absolute_difference: 500, percentage_difference: null },
          energy: { baseline: 100, other: 100, absolute_difference: 0, percentage_difference: 0 },
          materials: { baseline: 120, other: 120, absolute_difference: 0, percentage_difference: 0 },
          technology: { baseline: 10, other: 10, absolute_difference: 0, percentage_difference: 0 },
          stability: { baseline: 510, other: 520, absolute_difference: 10, percentage_difference: 1.9607843137254901 },
          executed_events: { baseline: 0, other: 1, absolute_difference: 1, percentage_difference: null },
          current_tick: { baseline: 2, other: 2, absolute_difference: 0, percentage_difference: 0 },
        },
      },
      current: {
        baseline_tick: 2,
        other_tick: 2,
        common_events: 0,
        metrics: {
          food: { baseline: 0, other: 500, absolute_difference: 500, percentage_difference: null },
        },
      },
      divergence_tick: 2,
      executions_only_in_baseline: [],
      executions_only_in_other: [{ event_id: 'windfall', tick: 2 }],
      entity_differences: [
        {
          faction_id: 'alpha',
          name_baseline: 'Alpha',
          name_other: 'Alpha',
          metrics: {
            food: { baseline: 0, other: 500, absolute_difference: 500, percentage_difference: null },
            population: { baseline: 102, other: 112, absolute_difference: 10, percentage_difference: 9.803921568627452 },
          },
        },
      ],
    },
  ],
  divergence_points: [{ baseline_timeline_id: 't-root', timeline_id: 't-child', tick: 2 }],
  series: [
    {
      tick: 0,
      metrics: {
        't-root': { population: 100, food: 100, energy: 100, materials: 100, technology: 10, stability: 500 },
        't-child': { population: 100, food: 100, energy: 100, materials: 100, technology: 10, stability: 500 },
      },
    },
    {
      tick: 2,
      metrics: {
        't-root': { population: 102, food: 0, energy: 100, materials: 120, technology: 10, stability: 510 },
        't-child': { population: 112, food: 500, energy: 100, materials: 120, technology: 10, stability: 520 },
      },
    },
  ],
};

describe('ComparisonView', () => {
  it('displays metrics, divergence, events and safe null percentages', () => {
    render(<ComparisonView result={sampleResult} />);
    expect(screen.getAllByText('Rich Branch').length).toBeGreaterThan(0);
    expect(screen.getByText('Diverged at tick 2')).toBeInTheDocument();
    expect(screen.getByText('windfall @ 2')).toBeInTheDocument();
    expect(screen.getAllByText('+9.8%').length).toBeGreaterThan(0);
    // Zero baseline food difference must render as an em dash, never NaN/Infinity.
    const foodRow = screen.getAllByText('Food').map((el) => el.closest('tr')).find(Boolean);
    expect(foodRow).toBeTruthy();
    expect(screen.queryByText(/NaN|Infinity/)).not.toBeInTheDocument();
    expect(screen.getAllByText('—').length).toBeGreaterThan(0);
  });
});

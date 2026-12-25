import { act, render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { useState } from 'react';
import { describe, expect, it, vi } from 'vitest';
import type { Condition, Faction, Job, Timeline } from '../api/types';
import { DEFAULT_PARAMS } from '../lib/definition';
import { stubFetch } from '../test/fetch';
import { ConditionBuilder, newComparison } from './ConditionBuilder';
import { FactionEditor } from './FactionEditor';
import { ForkDialog } from './ForkDialog';
import { SimulationPanel } from './SimulationPanel';
import { ConfirmDialog, IntField, Tabs } from './ui';

describe('ConfirmDialog', () => {
  it('requires the exact name before a destructive action', async () => {
    const onConfirm = vi.fn().mockResolvedValue(undefined);
    const onClose = vi.fn();
    render(<ConfirmDialog open title="Delete universe" confirmLabel="Delete" typeToConfirm="Terra" message="Sure?" onConfirm={onConfirm} onClose={onClose} />);
    const button = screen.getByRole('button', { name: 'Delete' });
    expect(button).toBeDisabled();
    await userEvent.type(screen.getByLabelText(/Type “Terra”/), 'Terra');
    await userEvent.click(button);
    expect(onConfirm).toHaveBeenCalledOnce();
    expect(onClose).toHaveBeenCalledOnce();
  });
});

describe('IntField', () => {
  it('reports whole numbers and explains invalid input', async () => {
    const onChange = vi.fn();
    render(<IntField label="Score" min={-100} max={100} value={0} onChange={onChange} />);
    const input = screen.getByLabelText('Score');
    await userEvent.clear(input);
    await userEvent.type(input, '-40');
    expect(onChange).toHaveBeenLastCalledWith(-40);
    await userEvent.clear(input);
    await userEvent.type(input, '2.5');
    expect(screen.getByText('Enter a whole number')).toBeInTheDocument();
    expect(input).toHaveAttribute('aria-invalid', 'true');
  });
});

describe('Tabs', () => {
  it('moves with the arrow keys', async () => {
    const Harness = () => {
      const [active, setActive] = useState('a');
      return <Tabs tabs={[{ id: 'a', label: 'Alpha' }, { id: 'b', label: 'Beta' }]} active={active} onChange={setActive} />;
    };
    render(<Harness />);
    screen.getByRole('tab', { name: 'Alpha' }).focus();
    await userEvent.keyboard('{ArrowRight}');
    expect(screen.getByRole('tab', { name: 'Beta' })).toHaveFocus();
    expect(screen.getByRole('tab', { name: 'Beta' })).toHaveAttribute('aria-selected', 'true');
  });
});

describe('FactionEditor', () => {
  it('adds factions with stable identifiers, edits and removes them', async () => {
    let latest: Faction[] = [];
    const Harness = () => {
      const [factions, setFactions] = useState<Faction[]>([]);
      latest = factions;
      return <FactionEditor factions={factions} onChange={setFactions} />;
    };
    render(<Harness />);
    for (const name of ['River Folk', 'River Folk']) {
      await userEvent.type(screen.getByLabelText('New faction name'), name);
      await userEvent.click(screen.getByRole('button', { name: 'Add faction' }));
    }
    expect(latest.map((f) => f.key)).toEqual(['river-folk', 'river-folk-2']);
    const population = screen.getAllByLabelText('Population')[0]!;
    await userEvent.clear(population);
    await userEvent.type(population, '5000');
    expect(latest[0]!.population).toBe(5000);
    await userEvent.click(screen.getAllByRole('button', { name: /Remove River Folk/ })[0]!);
    expect(latest.map((f) => f.key)).toEqual(['river-folk-2']);
  });
});

describe('ConditionBuilder', () => {
  it('turns a comparison into an AND group', async () => {
    let latest: Condition = newComparison('a');
    const Harness = () => {
      const [value, setValue] = useState<Condition>(latest);
      latest = value;
      return <ConditionBuilder value={value} onChange={setValue} factions={[{ key: 'a', name: 'A' }]} requireFaction />;
    };
    render(<Harness />);
    await userEvent.selectOptions(screen.getByLabelText('Condition type'), 'and');
    await userEvent.click(screen.getByRole('button', { name: 'Add condition' }));
    expect(latest.and).toHaveLength(2);
    expect(latest.and![1]).toMatchObject({ faction: 'a', field: 'food' });
  });
});

const timeline = {
  id: 't1',
  name: 'Root',
  currentTick: 100,
  forkTick: 0,
  activeJobId: null,
  params: DEFAULT_PARAMS,
  status: 'active',
} as Timeline;

class FakeEventSource {
  static CLOSED = 2;
  static instances: FakeEventSource[] = [];
  readyState = 1;
  onerror: (() => void) | null = null;
  closed = false;
  private listeners = new Map<string, (event: MessageEvent) => void>();
  constructor(readonly url: string) {
    FakeEventSource.instances.push(this);
  }
  addEventListener(type: string, listener: (event: MessageEvent) => void) {
    this.listeners.set(type, listener);
  }
  emit(type: string, job: Partial<Job>) {
    this.listeners.get(type)?.({ data: JSON.stringify(job) } as MessageEvent);
  }
  close() {
    this.closed = true;
  }
}

describe('SimulationPanel', () => {
  it('starts a job, shows live progress and reports the result', async () => {
    vi.stubGlobal('EventSource', FakeEventSource);
    FakeEventSource.instances = [];
    const job = { id: 'j1', status: 'queued', requestedTicks: 25, completedTicks: 0, startTick: 100 };
    const calls = stubFetch(() => ({ status: 202, body: job }));
    const onChange = vi.fn();
    render(<SimulationPanel timeline={timeline} canRun onChange={onChange} />);

    const ticks = screen.getByLabelText('Ticks');
    await userEvent.clear(ticks);
    await userEvent.type(ticks, '25');
    await userEvent.click(screen.getByRole('button', { name: 'Run simulation' }));
    expect(calls[0]).toMatchObject({ method: 'POST', path: '/timelines/t1/simulate', body: { ticks: 25 } });
    expect(screen.getByRole('button', { name: 'Run simulation' })).toBeDisabled();

    const source = FakeEventSource.instances[0]!;
    expect(source.url).toBe('/api/v1/jobs/j1/stream');
    act(() => source.emit('progress', { ...job, status: 'running', completedTicks: 10 } as Job));
    expect(screen.getByLabelText('Simulating: 10 of 25 ticks')).toHaveAttribute('value', '10');
    expect(screen.getByTestId('current-tick')).toHaveTextContent('110');
    expect(screen.getByRole('button', { name: 'Cancel' })).toBeEnabled();

    act(() => source.emit('done', { ...job, status: 'succeeded', completedTicks: 25 } as Job));
    expect(screen.getByRole('status')).toHaveTextContent('Simulation finished: 25 ticks committed.');
    expect(source.closed).toBe(true);
    expect(onChange).toHaveBeenCalledTimes(2);
  });

  it('offers no controls to a viewer', () => {
    render(<SimulationPanel timeline={timeline} canRun={false} onChange={() => {}} />);
    expect(screen.queryByRole('button', { name: 'Run simulation' })).not.toBeInTheDocument();
  });
});

describe('ForkDialog', () => {
  it('branches from the chosen tick with a scenario as ordinary overrides', async () => {
    const calls = stubFetch(() => ({ status: 201, body: { id: 't2' } }));
    const onForked = vi.fn();
    render(<ForkDialog timeline={timeline} factions={[{ key: 'a', name: 'A' }]} tick={100} onClose={() => {}} onForked={onForked} />);
    const dialog = screen.getByRole('dialog');
    await userEvent.selectOptions(within(dialog).getByLabelText('Scenario'), 'scarcity');
    expect(within(dialog).getByLabelText('Branch name')).toHaveValue('Resource scarcity');
    await userEvent.click(within(dialog).getByRole('button', { name: 'Create branch' }));
    expect(calls[0]).toMatchObject({
      path: '/timelines/t1/fork',
      body: { tick: 100, name: 'Resource scarcity', params: { foodProductionRate: 900, energyProductionRate: 800 }, events: [] },
    });
    expect(onForked).toHaveBeenCalledWith({ id: 't2' });
  });
});

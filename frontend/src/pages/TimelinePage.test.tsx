import { describe, expect, it, vi } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { MockEventSource } from '../test/setup';
import { TimelinePage } from './TimelinePage';

const simulate = vi.fn();
const forkTimeline = vi.fn();
const baseRules = {
  food_production_per_population: 2,
  food_consumption_per_population: 1,
  energy_production_per_population: 1,
  energy_consumption_per_population: 1,
  materials_production_per_ten_population: 1,
  population_growth_basis_points: 100,
  shortage_population_decline_basis_points: 200,
  shortage_stability_penalty: 20,
  normal_stability_recovery: 5,
  technology_production_bonus_per_point_bps: 0,
  technology_stability_bonus_per_point_bps: 0,
  conditional_rules: [],
};

const faction = {
  id: 'sol', name: 'Sol', population: 100, food: 100, energy: 100, materials: 100,
  technology: 10, stability: 500,
  production_modifiers: { food: 0, energy: 0, materials: 0 },
  consumption_modifiers: { food: 0, energy: 0, materials: 0 },
};

const timeline = {
  id: 'tl-1', universe_id: 'u-1', parent_timeline_id: null, fork_tick: 0,
  name: 'Root Timeline', description: '', current_tick: 0, status: 'active',
  rules: baseRules, events: [], head_hash: 'abc123',
  created_at: '', updated_at: '',
};

const snapshot = {
  timeline_id: 'tl-1', tick: 0, state_hash: 'abc123', created_at: '',
  state: { schema_version: 1, tick: 0, rng_state: '1', factions: [faction], relationships: [], executed_event_ids: [] },
};

vi.mock('../api/client', () => ({
  api: {
    getTimeline: vi.fn(async () => ({ timeline })),
    getUniverse: vi.fn(async () => ({ universe: { id: 'u-1', access: 'owner' } })),
    listSnapshots: vi.fn(async () => ({ snapshots: [snapshot] })),
    listExecutions: vi.fn(async () => ({ executions: [] })),
    simulate: (...args: unknown[]) => simulate(...args),
    cancelJob: vi.fn(async () => ({ job: { from_tick: 0, progressed_ticks: 1 } })),
    forkTimeline: (...args: unknown[]) => forkTimeline(...args),
    putTimelineRules: vi.fn(async () => ({})),
    deleteTimeline: vi.fn(async () => ({})),
    addEvent: vi.fn(async () => ({})),
    deleteEvent: vi.fn(async () => ({})),
  },
}));

function renderPage() {
  return render(
    <MemoryRouter initialEntries={['/timelines/tl-1']}>
      <Routes>
        <Route path="/timelines/:id" element={<TimelinePage />} />
        <Route path="/universes/:id" element={<div>Universe page</div>} />
      </Routes>
    </MemoryRouter>,
  );
}

describe('Timeline workspace', () => {
  it('runs a simulation and reflects SSE progress', async () => {
    const user = userEvent.setup();
    simulate.mockResolvedValue({
      job: { id: 'job-1', from_tick: 0, target_tick: 10, status: 'queued', progressed_ticks: 0, last_hash: '' },
    });
    renderPage();
    expect(await screen.findByText('Root Timeline')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Run 10 ticks' }));
    expect(simulate).toHaveBeenCalledWith('tl-1', 10);
    const source = MockEventSource.instances.at(-1);
    expect(source?.url).toBe('/api/v1/jobs/job-1/stream');
    source?.emit('progress', {
      job_id: 'job-1', timeline_id: 'tl-1', status: 'running', tick: 3, target_tick: 10,
      progressed_ticks: 3, state_hash: 'hash3', timestamp: 1,
    });
    expect(await screen.findByText(/Simulating… 3 \/ 10 ticks/)).toBeInTheDocument();
  });

  it('creates a branch from a selected historical tick', async () => {
    const user = userEvent.setup();
    forkTimeline.mockResolvedValue({ timeline: { ...timeline, id: 'tl-2' } });
    renderPage();
    expect(await screen.findByText('Root Timeline')).toBeInTheDocument();
    await user.click(screen.getByRole('tab', { name: 'Branch timeline' }));
    await user.type(screen.getByLabelText('New timeline name'), 'Cooperative Future');
    await user.click(screen.getByRole('button', { name: 'Create branch' }));
    await waitFor(() => expect(forkTimeline).toHaveBeenCalledWith('tl-1', 0, 'Cooperative Future'));
  });
});

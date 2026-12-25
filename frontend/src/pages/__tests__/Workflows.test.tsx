import { describe, expect, it, vi, beforeEach } from 'vitest';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { UniverseWizardPage } from '../UniverseWizardPage';
import { CompareTabPanel } from '../../components/workspace/CompareTabPanel';
import { api } from '../../api/client';
import { DEFAULT_RULE_CONFIG, type Timeline } from '../../types/chronos';

vi.mock('../../api/client', async () => {
  const actual = await vi.importActual<typeof import('../../api/client')>('../../api/client');
  return {
    ...actual,
    api: {
      ...actual.api,
      createUniverse: vi.fn(),
      compareTimelines: vi.fn(),
    },
  };
});

describe('Frontend page workflows', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('UniverseWizardPage loads starter preset and creates universe via API', async () => {
    vi.mocked(api.createUniverse).mockResolvedValueOnce({
      universe: {
        id: 'u-1',
        owner_id: 'user-1',
        name: 'Helios Triumvirate',
        description: 'desc',
        seed: 2026042,
        schema_version: 1,
        initial_config: DEFAULT_RULE_CONFIG,
        is_archived: false,
        created_at: '',
        updated_at: '',
      },
      root_timeline: {
        id: 't-1',
        universe_id: 'u-1',
        fork_tick: 0,
        name: 'Prime Timeline',
        description: '',
        current_tick: 0,
        config: DEFAULT_RULE_CONFIG,
        status: 'active',
        is_root: true,
        created_at: '',
        updated_at: '',
      },
    });

    render(
      <MemoryRouter>
        <UniverseWizardPage />
      </MemoryRouter>
    );

    fireEvent.click(screen.getByRole('button', { name: /Load Three-Civilization Template/i }));
    fireEvent.click(screen.getByRole('button', { name: /Continue/i }));
    expect(screen.getByText(/Factions & Civilizations \(3\)/i)).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: /Continue/i }));
    fireEvent.click(screen.getByRole('button', { name: /Create Universe/i }));

    await waitFor(() => {
      expect(api.createUniverse).toHaveBeenCalledTimes(1);
    });
    const payload = vi.mocked(api.createUniverse).mock.calls[0]?.[0];
    expect(payload?.name).toBe('Helios Triumvirate');
    expect(payload?.factions).toHaveLength(3);
  });

  it('CompareTabPanel renders divergence and safe N/A for zero-base percentage diffs', async () => {
    const timelines: Timeline[] = [
      {
        id: 'tl-1',
        universe_id: 'u-1',
        fork_tick: 0,
        name: 'Prime',
        description: '',
        current_tick: 5,
        config: DEFAULT_RULE_CONFIG,
        status: 'active',
        is_root: true,
        created_at: '',
        updated_at: '',
      },
      {
        id: 'tl-2',
        universe_id: 'u-1',
        parent_timeline_id: 'tl-1',
        fork_tick: 2,
        name: 'Scarcity',
        description: '',
        current_tick: 5,
        config: DEFAULT_RULE_CONFIG,
        status: 'active',
        is_root: false,
        created_at: '',
        updated_at: '',
      },
    ];

    vi.mocked(api.compareTimelines).mockResolvedValueOnce({
      timelines: [
        {
          timeline_id: 'tl-1',
          name: 'Prime',
          current_tick: 5,
          compared_tick: 5,
          state_hash: 'aaa',
          summary: {
            total_population: 105,
            total_food: 0,
            total_energy: 100,
            total_materials: 150,
            avg_technology: 10,
            avg_stability: 525,
            faction_count: 1,
            shortage_count: 0,
            events_executed: 0,
          },
          state: {
            schema_version: 1,
            tick: 5,
            seed: 42,
            rng_state: 1,
            factions: [],
            relationships: [],
            executed_event_keys: [],
          },
          series: [],
          executed_events: [],
        },
        {
          timeline_id: 'tl-2',
          name: 'Scarcity',
          current_tick: 5,
          compared_tick: 5,
          state_hash: 'bbb',
          summary: {
            total_population: 98,
            total_food: 20,
            total_energy: 80,
            total_materials: 140,
            avg_technology: 10,
            avg_stability: 480,
            faction_count: 1,
            shortage_count: 1,
            events_executed: 1,
          },
          state: {
            schema_version: 1,
            tick: 5,
            seed: 42,
            rng_state: 1,
            factions: [],
            relationships: [],
            executed_event_keys: [],
          },
          series: [],
          executed_events: [],
        },
      ],
      comparisons: [
        {
          base_timeline_id: 'tl-1',
          target_timeline_id: 'tl-2',
          divergence_tick: 3,
          population: { base: 105, target: 98, absolute_diff: -7, percent_diff: -6.67 },
          food: { base: 0, target: 20, absolute_diff: 20, percent_diff: null },
          energy: { base: 100, target: 80, absolute_diff: -20, percent_diff: -20 },
          materials: { base: 150, target: 140, absolute_diff: -10, percent_diff: -6.67 },
          avg_technology: { base: 10, target: 10, absolute_diff: 0, percent_diff: 0 },
          avg_stability: { base: 525, target: 480, absolute_diff: -45, percent_diff: -8.57 },
          current_tick: { base: 5, target: 5, absolute_diff: 0, percent_diff: 0 },
          executed_events: { base: 0, target: 1, absolute_diff: 1, percent_diff: null },
          factions: [],
        },
      ],
    });

    render(<CompareTabPanel timelines={timelines} />);
    fireEvent.click(screen.getByRole('button', { name: /Compare Selected/i }));

    await waitFor(() => {
      expect(screen.getByText(/First Divergence: Tick 3/i)).toBeInTheDocument();
    });
    expect(screen.getAllByText(/N\/A/).length).toBeGreaterThan(0);
    expect(screen.queryByText(/NaN|Infinity/)).not.toBeInTheDocument();
  });
});

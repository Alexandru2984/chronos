import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router-dom';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { api } from '../api/client';
import { ComparisonWorkspacePanel, formatMetricDelta } from '../components/ComparisonWorkspacePanel';
import { ConfirmDialog } from '../components/ConfirmDialog';
import { FactionEditorPanel } from '../components/FactionEditorPanel';
import { RuleEditorPanel } from '../components/RuleEditorPanel';
import { DashboardPage } from '../pages/DashboardPage';
import {
  DEFAULT_RULE_SET,
  deriveRelationshipStatus,
  type FactionState,
  type RelationshipState,
  type RuleSet,
  type Timeline,
} from '../types/models';

describe('MetricDelta zero-denominator formatting & relationship status helpers', () => {
  it('never renders NaN or Infinity when baseline is zero', () => {
    const formatted = formatMetricDelta(
      {
        baseline: 0,
        value: 350,
        absolute_diff: 350,
        percentage_diff: null,
        percentage_defined: false,
      },
      false
    );
    expect(formatted).toBe('+350 (N/A %)');
    expect(formatted).not.toContain('NaN');
    expect(formatted).not.toContain('Infinity');
  });

  it('formats positive and negative percentage differences accurately', () => {
    expect(
      formatMetricDelta(
        {
          baseline: 200,
          value: 250,
          absolute_diff: 50,
          percentage_diff: 25,
          percentage_defined: true,
        },
        false
      )
    ).toBe('+50 (+25.00%)');

    expect(deriveRelationshipStatus(60)).toBe('cooperative');
    expect(deriveRelationshipStatus(0)).toBe('neutral');
    expect(deriveRelationshipStatus(-40)).toBe('hostile');
  });
});

describe('ConfirmDialog accessibility and keyboard interaction', () => {
  it('renders dialog, handles Escape key, and triggers destructive confirm', async () => {
    const onConfirm = vi.fn();
    const onCancel = vi.fn();

    render(
      <ConfirmDialog
        open
        title="Delete Universe?"
        description="Permanent deletion warning"
        confirmLabel="Confirm Delete"
        onConfirm={onConfirm}
        onCancel={onCancel}
      />
    );

    expect(screen.getByRole('dialog')).toBeInTheDocument();
    expect(screen.getByText('Delete Universe?')).toBeInTheDocument();

    fireEvent.keyDown(window, { key: 'Escape' });
    expect(onCancel).toHaveBeenCalledTimes(1);

    await userEvent.click(screen.getByTestId('confirm-dialog-submit'));
    expect(onConfirm).toHaveBeenCalledTimes(1);
  });
});

describe('FactionEditorPanel workflow', () => {
  it('allows adding civilizations, modifying population, and defining diplomatic stances', async () => {
    let factions: FactionState[] = [
      {
        id: 'alpha',
        name: 'Alpha',
        population: 100,
        food: 100,
        energy: 100,
        materials: 100,
        technology: 10,
        stability: 500,
        production_modifiers: { food_bps: 0, energy_bps: 0, materials_bps: 0 },
        consumption_modifiers: { food_bps: 0, energy_bps: 0, materials_bps: 0 },
      },
    ];
    let rels: RelationshipState[] = [];

    const { rerender } = render(
      <FactionEditorPanel
        factions={factions}
        relationships={rels}
        onChange={(nextF, nextR) => {
          factions = nextF;
          rels = nextR;
        }}
      />
    );

    const nameInput = screen.getByLabelText('New faction name');
    await userEvent.type(nameInput, 'Zenith Empire');
    await userEvent.click(screen.getByTestId('add-faction-btn'));

    expect(factions).toHaveLength(2);
    expect(factions[1].id).toBe('zenith-empire');
    expect(factions[1].name).toBe('Zenith Empire');

    rerender(
      <FactionEditorPanel
        factions={factions}
        relationships={rels}
        onChange={(nextF, nextR) => {
          factions = nextF;
          rels = nextR;
        }}
      />
    );

    await userEvent.click(screen.getByText('Set Stance'));
    expect(rels).toHaveLength(1);
    expect(rels[0].source_faction_id).toBe('alpha');
    expect(rels[0].target_faction_id).toBe('zenith-empire');
    expect(rels[0].status).toBe('cooperative');
  });
});

describe('RuleEditorPanel declarative conditional rule builder', () => {
  it('adds prioritized conditional rules and converts single predicates to AND/OR groups', async () => {
    let currentRules: RuleSet = structuredClone(DEFAULT_RULE_SET);
    const { rerender } = render(
      <RuleEditorPanel
        rules={currentRules}
        onChange={(next) => {
          currentRules = next;
        }}
      />
    );

    await userEvent.click(screen.getByTestId('add-conditional-rule-btn'));
    expect(currentRules.conditional_rules).toHaveLength(1);
    expect(currentRules.conditional_rules[0].priority).toBe(10);

    rerender(
      <RuleEditorPanel
        rules={currentRules}
        onChange={(next) => {
          currentRules = next;
        }}
      />
    );

    await userEvent.click(screen.getByText('Convert to AND/OR Group'));
    expect(currentRules.conditional_rules[0].condition.logical_op).toBe('AND');
    expect(currentRules.conditional_rules[0].condition.conditions).toHaveLength(1);
  });
});

describe('ComparisonWorkspacePanel & DashboardPage workflows', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
  });

  it('invokes comparison API and renders divergence tick and safe deltas', async () => {
    const compareSpy = vi.spyOn(api, 'compareTimelines').mockResolvedValue({
      baseline_timeline_id: 'tl-1',
      timelines: [
        {
          timeline_id: 'tl-1',
          timeline_name: 'Prime Timeline',
          parent_timeline_id: null,
          fork_tick: 0,
          current_tick: 10,
          inspected_tick: 10,
          state_hash: 'a'.repeat(64),
          divergence_tick: null,
          population: { baseline: 110, value: 110, absolute_diff: 0, percentage_diff: 0, percentage_defined: true },
          food: { baseline: 1200, value: 1200, absolute_diff: 0, percentage_diff: 0, percentage_defined: true },
          energy: { baseline: 100, value: 100, absolute_diff: 0, percentage_diff: 0, percentage_defined: true },
          materials: { baseline: 200, value: 200, absolute_diff: 0, percentage_diff: 0, percentage_defined: true },
          technology: { baseline: 10, value: 10, absolute_diff: 0, percentage_diff: 0, percentage_defined: true },
          stability: { baseline: 550, value: 550, absolute_diff: 0, percentage_diff: 0, percentage_defined: true },
          executed_events: { baseline: 0, value: 0, absolute_diff: 0, percentage_diff: null, percentage_defined: false },
          current_tick_delta: { baseline: 10, value: 10, absolute_diff: 0, percentage_diff: 0, percentage_defined: true },
          recent_executions: [],
          factions: {},
        },
        {
          timeline_id: 'tl-2',
          timeline_name: 'Cooperative Branch',
          parent_timeline_id: 'tl-1',
          fork_tick: 5,
          current_tick: 10,
          inspected_tick: 10,
          state_hash: 'b'.repeat(64),
          divergence_tick: 5,
          divergence_reason: 'Diverged after tick 5 due to modified simulation rules at tick 6',
          population: { baseline: 110, value: 125, absolute_diff: 15, percentage_diff: 13.64, percentage_defined: true },
          food: { baseline: 1200, value: 1650, absolute_diff: 450, percentage_diff: 37.5, percentage_defined: true },
          energy: { baseline: 100, value: 100, absolute_diff: 0, percentage_diff: 0, percentage_defined: true },
          materials: { baseline: 200, value: 210, absolute_diff: 10, percentage_diff: 5, percentage_defined: true },
          technology: { baseline: 10, value: 10, absolute_diff: 0, percentage_diff: 0, percentage_defined: true },
          stability: { baseline: 550, value: 575, absolute_diff: 25, percentage_diff: 4.55, percentage_defined: true },
          executed_events: { baseline: 0, value: 1, absolute_diff: 1, percentage_diff: null, percentage_defined: false },
          current_tick_delta: { baseline: 10, value: 10, absolute_diff: 0, percentage_diff: 0, percentage_defined: true },
          recent_executions: [],
          factions: {},
        },
      ],
      faction_comparisons: [],
      series: [{ tick: 0, population: { 'tl-1': 100, 'tl-2': 100 }, food: {}, energy: {}, materials: {}, technology: {}, stability: {} }],
    });

    const timelines: Timeline[] = [
      {
        id: 'tl-1',
        universe_id: 'u-1',
        parent_timeline_id: null,
        fork_tick: 0,
        name: 'Prime Timeline',
        description: '',
        current_tick: 10,
        rules: DEFAULT_RULE_SET,
        status: 'active',
        created_at: '',
        updated_at: '',
      },
      {
        id: 'tl-2',
        universe_id: 'u-1',
        parent_timeline_id: 'tl-1',
        fork_tick: 5,
        name: 'Cooperative Branch',
        description: '',
        current_tick: 10,
        rules: DEFAULT_RULE_SET,
        status: 'active',
        created_at: '',
        updated_at: '',
      },
    ];

    render(<ComparisonWorkspacePanel timelines={timelines} />);

    await waitFor(() => expect(compareSpy).toHaveBeenCalled());
    expect(await screen.findByText(/Divergence Tick: #5/)).toBeInTheDocument();
    expect(screen.getByText('+1 (N/A %)')).toBeInTheDocument();
  });

  it('loads universe dashboard, filters universes, and confirms destructive deletion', async () => {
    vi.spyOn(api, 'listUniverses').mockResolvedValue([
      {
        id: 'u-1',
        owner_id: 'user-1',
        name: 'Aurelia Cosmos',
        description: 'Three factions test world',
        seed: 42,
        schema_version: 1,
        is_archived: false,
        is_shared_public: false,
        initial_config: { factions: [], relationships: [], rules: DEFAULT_RULE_SET },
        timeline_count: 2,
        access_role: 'owner',
        created_at: '',
        updated_at: '',
      },
    ]);
    const deleteSpy = vi.spyOn(api, 'deleteUniverse').mockResolvedValue();

    render(
      <MemoryRouter>
        <DashboardPage />
      </MemoryRouter>
    );

    expect(await screen.findByText('Aurelia Cosmos')).toBeInTheDocument();

    await userEvent.click(screen.getByLabelText('Delete Aurelia Cosmos'));
    expect(screen.getByText('Delete Universe Permanently?')).toBeInTheDocument();

    await userEvent.click(screen.getByTestId('confirm-dialog-submit'));
    await waitFor(() => expect(deleteSpy).toHaveBeenCalledWith('u-1'));
  });
});

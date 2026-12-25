import { describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen } from '@testing-library/react';
import { ConfirmDialog } from '../ConfirmDialog';
import { RuleConfigEditor } from '../RuleConfigEditor';
import { ConditionBuilder } from '../ConditionBuilder';
import { FactionEditorPanel } from '../FactionEditorPanel';
import { DEFAULT_RULE_CONFIG, type Condition, type FactionInput, type RelationshipInput } from '../../types/chronos';
import { useState } from 'react';

describe('ConfirmDialog', () => {
  it('renders dialog, handles confirm, cancel, and Escape key', () => {
    const onConfirm = vi.fn();
    const onCancel = vi.fn();
    render(
      <ConfirmDialog
        open
        title="Delete Universe?"
        message="This action is permanent."
        confirmLabel="Delete Now"
        onConfirm={onConfirm}
        onCancel={onCancel}
      />
    );

    expect(screen.getByRole('dialog')).toBeInTheDocument();
    expect(screen.getByText('Delete Universe?')).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: 'Delete Now' }));
    expect(onConfirm).toHaveBeenCalledTimes(1);

    fireEvent.keyDown(window, { key: 'Escape' });
    expect(onCancel).toHaveBeenCalledTimes(1);
  });
});

describe('RuleConfigEditor', () => {
  it('updates simulation rule parameters and resets to defaults', () => {
    function Wrapper() {
      const [cfg, setCfg] = useState({ ...DEFAULT_RULE_CONFIG });
      return <RuleConfigEditor value={cfg} onChange={setCfg} />;
    }

    render(<Wrapper />);
    const growthInput = screen.getByLabelText(/Population Growth/i) as HTMLInputElement;
    expect(growthInput.value).toBe('100');

    fireEvent.change(growthInput, { target: { value: '250' } });
    expect(growthInput.value).toBe('250');

    fireEvent.click(screen.getByRole('button', { name: /Reset Defaults/i }));
    expect(growthInput.value).toBe('100');
  });
});

describe('ConditionBuilder', () => {
  it('adds and removes logical AND/OR predicate clauses', () => {
    let latest: Condition = { field: 'population', op: 'gte', value: 100 };
    function Wrapper() {
      const [cond, setCond] = useState<Condition>(latest);
      return (
        <ConditionBuilder
          value={cond}
          onChange={(next) => {
            latest = next;
            setCond(next);
          }}
          factionKeys={['alpha', 'beta']}
        />
      );
    }

    render(<Wrapper />);
    fireEvent.click(screen.getByRole('button', { name: /Add Clause/i }));
    expect(latest.logic).toBe('and');
    expect(latest.children).toHaveLength(2);

    fireEvent.change(screen.getByLabelText('Logical combinator'), { target: { value: 'or' } });
    expect(latest.logic).toBe('or');

    const removeButtons = screen.getAllByRole('button', { name: /Remove clause/i });
    fireEvent.click(removeButtons[0]!);
    expect(latest.logic).toBeUndefined();
    expect(latest.field).toBe('stability');
  });
});

describe('FactionEditorPanel', () => {
  it('supports adding factions and diplomatic relationships with live status derivation', () => {
    function Wrapper() {
      const [factions, setFactions] = useState<FactionInput[]>([
        {
          key: 'alpha',
          name: 'Alpha',
          description: '',
          population: 100,
          food: 100,
          energy: 100,
          materials: 100,
          technology: 10,
          stability: 500,
          production_modifiers: { food_bps: 0, energy_bps: 0, materials_bps: 0 },
          consumption_modifiers: { food_bps: 0, energy_bps: 0 },
        },
      ]);
      const [rels, setRels] = useState<RelationshipInput[]>([]);
      return (
        <FactionEditorPanel
          factions={factions}
          relationships={rels}
          onChangeFactions={setFactions}
          onChangeRelationships={setRels}
        />
      );
    }

    render(<Wrapper />);
    expect(screen.getByText(/Factions & Civilizations \(1\)/i)).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: /Add Faction/i }));
    expect(screen.getByText(/Factions & Civilizations \(2\)/i)).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: /Add Relationship/i }));
    expect(screen.getByText(/Diplomatic Relationships \(1\)/i)).toBeInTheDocument();

    const slider = screen.getByLabelText('Relationship score');
    fireEvent.change(slider, { target: { value: '75' } });
    expect(screen.getByText('allied')).toBeInTheDocument();
  });
});

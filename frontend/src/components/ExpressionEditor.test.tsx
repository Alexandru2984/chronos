import { describe, expect, it, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { EffectsEditor, PredicateEditor } from './ExpressionEditor';
import { defaultFaction } from '../utils/defaults';

describe('ExpressionEditor', () => {
  it('edits a comparison predicate', async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    render(<PredicateEditor prefix="p" value={{ comparator: 'gte', field: 'stability', value: 500 }} factions={[defaultFaction(1)]} onChange={onChange} />);
    await user.selectOptions(screen.getByLabelText('Operator'), 'lt');
    expect(onChange).toHaveBeenCalledWith({ comparator: 'lt', field: 'stability', value: 500 });
  });

  it('switches to an AND group with two conditions', async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    render(<PredicateEditor prefix="p" value={{ comparator: 'gte', field: 'stability', value: 500 }} factions={[defaultFaction(1)]} onChange={onChange} />);
    await user.selectOptions(screen.getByLabelText('Logic'), 'AND');
    expect(onChange).toHaveBeenCalledWith(expect.objectContaining({ op: 'AND' }));
    expect(onChange.mock.calls[0]?.[0].conditions).toHaveLength(2);
  });

  it('adds and removes effects', async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    render(<EffectsEditor effects={[{ target_faction_id: 'faction-1', resource: 'food', delta: 50 }]} factions={[defaultFaction(1)]} onChange={onChange} />);
    await user.click(screen.getByRole('button', { name: '+ Add effect' }));
    expect(onChange).toHaveBeenCalledWith(expect.arrayContaining([expect.objectContaining({ delta: 50 }), expect.objectContaining({ delta: 50 })]));
    await user.click(screen.getByRole('button', { name: 'Remove effect 1' }));
    expect(onChange).toHaveBeenLastCalledWith([]);
  });
});

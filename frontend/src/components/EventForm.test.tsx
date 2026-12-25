import { describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { EventForm } from './EventForm';
import type { EventInput } from '../api/types';

describe('EventForm', () => {
  it('creates a scheduled event with validated payload', async () => {
    const user = userEvent.setup();
    const onSubmit = vi.fn().mockResolvedValue(undefined);
    render(<EventForm factionIds={['alpha', 'beta']} currentTick={5} onSubmit={onSubmit} />);

    await user.type(screen.getByLabelText(/^Event ID/), 'harvest-festival');
    await user.type(screen.getByLabelText(/^Name/), 'Harvest Festival');
    await user.selectOptions(screen.getByLabelText('Target faction'), 'alpha');
    const tickInput = screen.getByLabelText(/^Scheduled tick/);
    await user.clear(tickInput);
    await user.type(tickInput, '10');
    const foodInput = screen.getByLabelText('Food delta');
    await user.clear(foodInput);
    await user.type(foodInput, '250');
    await user.click(screen.getByRole('button', { name: 'Create event' }));

    expect(onSubmit).toHaveBeenCalledTimes(1);
    const payload = onSubmit.mock.calls[0]?.[0] as EventInput;
    expect(payload).toMatchObject({
      id: 'harvest-festival',
      name: 'Harvest Festival',
      trigger_type: 'scheduled',
      scheduled_tick: 10,
      repeat_every: 0,
      target_faction_id: 'alpha',
      enabled: true,
      effects: { food_delta: 250 },
    });
  });

  it('rejects scheduled events in the past and invalid identifiers', async () => {
    const user = userEvent.setup();
    const onSubmit = vi.fn();
    render(<EventForm factionIds={['alpha']} currentTick={5} onSubmit={onSubmit} />);

    await user.type(screen.getByLabelText(/^Event ID/), 'BAD ID');
    await user.type(screen.getByLabelText(/^Name/), 'Oops');
    await user.click(screen.getByRole('button', { name: 'Create event' }));
    expect(await screen.findByText(/Event ID must start/)).toBeInTheDocument();
    expect(onSubmit).not.toHaveBeenCalled();

    const idInput = screen.getByLabelText(/^Event ID/);
    await user.clear(idInput);
    await user.type(idInput, 'past-event');
    const tickInput = screen.getByLabelText(/^Scheduled tick/);
    await user.clear(tickInput);
    await user.type(tickInput, '3');
    await user.click(screen.getByRole('button', { name: 'Create event' }));
    expect(await screen.findByText(/must be greater than the current tick/)).toBeInTheDocument();
    expect(onSubmit).not.toHaveBeenCalled();
  });

  it('creates a conditional one-time event with a predicate', async () => {
    const user = userEvent.setup();
    const onSubmit = vi.fn().mockResolvedValue(undefined);
    render(<EventForm factionIds={['alpha', 'beta']} currentTick={0} onSubmit={onSubmit} />);

    await user.type(screen.getByLabelText(/^Event ID/), 'famine-response');
    await user.type(screen.getByLabelText(/^Name/), 'Famine Response');
    await user.selectOptions(screen.getByLabelText('Trigger type'), 'conditional');
    expect(screen.getByText(/evaluated after stability updates/i)).toBeInTheDocument();
    expect(screen.getByLabelText('One-time event')).toBeChecked();
    const stabilityDelta = screen.getByLabelText('Stability delta');
    fireEvent.change(stabilityDelta, { target: { value: '-25' } });
    await user.click(screen.getByRole('button', { name: 'Create event' }));

    expect(onSubmit).toHaveBeenCalledTimes(1);
    const payload = onSubmit.mock.calls[0]?.[0] as EventInput;
    expect(payload.trigger_type).toBe('conditional');
    expect(payload.one_time).toBe(true);
    expect(payload.condition?.type).toBe('comparison');
    expect(payload.condition?.operator).toBe('gte');
    expect(payload.effects.stability_delta).toBe(-25);
  });

  it('adds relationship deltas', async () => {
    const user = userEvent.setup();
    const onSubmit = vi.fn().mockResolvedValue(undefined);
    render(<EventForm factionIds={['alpha', 'beta']} currentTick={0} onSubmit={onSubmit} />);

    await user.type(screen.getByLabelText(/^Event ID/), 'treaty');
    await user.type(screen.getByLabelText(/^Name/), 'Treaty');
    await user.click(screen.getByRole('button', { name: '+ Add relationship delta' }));
    const deltaInput = screen.getByLabelText('Score delta (-200 to 200)');
    await user.clear(deltaInput);
    await user.type(deltaInput, '40');
    await user.click(screen.getByRole('button', { name: 'Create event' }));

    const payload = onSubmit.mock.calls[0]?.[0] as EventInput;
    expect(payload.effects.relationship_deltas).toEqual([{ source: 'alpha', target: 'beta', delta: 40 }]);
  });
});

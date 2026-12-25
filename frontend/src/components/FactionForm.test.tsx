import { describe, expect, it, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { FactionForm } from './FactionForm';
import type { FactionInput } from '../api/types';

describe('FactionForm', () => {
  it('validates required identifiers and ranges', async () => {
    const user = userEvent.setup();
    const onSubmit = vi.fn();
    render(<FactionForm onSubmit={onSubmit} />);
    await user.click(screen.getByRole('button', { name: 'Save faction' }));
    expect(await screen.findByText(/Stable ID must start/)).toBeInTheDocument();
    expect(onSubmit).not.toHaveBeenCalled();

    await user.type(screen.getByLabelText(/^Stable ID/), 'alpha');
    await user.type(screen.getByLabelText(/^Name/), 'Alpha');
    const stability = screen.getByLabelText('Stability (0–1000)');
    await user.clear(stability);
    await user.type(stability, '1500');
    await user.click(screen.getByRole('button', { name: 'Save faction' }));
    expect(await screen.findByText(/Stability must be an integer between 0 and 1000/)).toBeInTheDocument();
    expect(onSubmit).not.toHaveBeenCalled();
  });

  it('submits a complete faction payload with modifiers', async () => {
    const user = userEvent.setup();
    const onSubmit = vi.fn().mockResolvedValue(undefined);
    render(<FactionForm onSubmit={onSubmit} />);
    await user.type(screen.getByLabelText(/^Stable ID/), 'solari');
    await user.type(screen.getByLabelText(/^Name/), 'Solari');
    const pop = screen.getByLabelText('Population');
    await user.clear(pop);
    await user.type(pop, '250');
    const prodFoods = screen.getAllByLabelText('Food');
    // First Food input is the initial resource; production modifiers are rendered later.
    expect(prodFoods.length).toBeGreaterThanOrEqual(2);
    await user.click(screen.getByRole('button', { name: 'Save faction' }));

    expect(onSubmit).toHaveBeenCalledTimes(1);
    const payload = onSubmit.mock.calls[0]?.[0] as FactionInput;
    expect(payload.stable_id).toBe('solari');
    expect(payload.name).toBe('Solari');
    expect(payload.population).toBe(250);
    expect(payload.production_modifiers).toEqual({ food: 0, energy: 0, materials: 0 });
    expect(payload.consumption_modifiers).toEqual({ food: 0, energy: 0, materials: 0 });
  });
});

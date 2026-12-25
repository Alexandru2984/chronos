import { beforeEach, describe, expect, it, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router-dom';
import { CreateUniversePage } from './CreateUniversePage';

const createUniverse = vi.fn();
vi.mock('../api/client', () => ({
  api: {
    createUniverse: (...args: unknown[]) => createUniverse(...args),
  },
}));

describe('Universe creation wizard', () => {
  beforeEach(() => vi.clearAllMocks());

  it('walks through steps and creates a universe', async () => {
    const user = userEvent.setup();
    createUniverse.mockResolvedValue({ universe: { id: 'u1' } });
    render(<MemoryRouter><CreateUniversePage /></MemoryRouter>);
    await user.type(screen.getByLabelText('Universe name'), 'New World');
    await user.click(screen.getByRole('button', { name: 'Next' }));
    expect(screen.getByRole('heading', { name: 'Factions' })).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: '+ Add faction' }));
    expect(screen.getByLabelText('Faction 3 id')).toHaveValue('faction-3');
    await user.click(screen.getByRole('button', { name: '3. Diplomacy & rules' }));
    expect(screen.getByRole('heading', { name: 'Core simulation rules' })).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: '4. Review' }));
    expect(screen.getByText(/New World/)).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Create universe' }));
    expect(createUniverse).toHaveBeenCalledTimes(1);
    expect(createUniverse.mock.calls[0]?.[0]).toMatchObject({ name: 'New World', seed: 42 });
  });

  it('loads the three-civilization template', async () => {
    const user = userEvent.setup();
    render(<MemoryRouter><CreateUniversePage /></MemoryRouter>);
    await user.click(screen.getByRole('button', { name: 'Load 3-civilization template' }));
    expect(screen.getByLabelText('Universe name')).toHaveValue('Three Civilizations');
    await user.click(screen.getByRole('button', { name: '2. Factions' }));
    expect(screen.getByLabelText('Faction 3 id')).toHaveValue('khar');
  });
});

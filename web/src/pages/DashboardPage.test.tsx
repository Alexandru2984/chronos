import { afterEach, describe, expect, it, vi } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { DashboardPage } from './DashboardPage';
import { ApiError } from '../api/client';

const listUniverses = vi.fn();

vi.mock('../api/client', () => ({
  api: { listUniverses: (...args: unknown[]) => listUniverses(...args) },
  ApiError: class extends Error {
    status: number;
    code: string;
    constructor(status: number, code: string, message: string) {
      super(message);
      this.status = status;
      this.code = code;
    }
  },
}));

vi.mock('../context/AuthContext', () => ({
  useAuth: () => ({ user: { id: 'u1', username: 'tester', display_name: 'Tester' } }),
}));

function renderPage() {
  return render(
    <MemoryRouter>
      <DashboardPage />
    </MemoryRouter>,
  );
}

describe('DashboardPage', () => {
  afterEach(() => {
    vi.clearAllMocks();
  });

  it('shows the empty state when no universes exist', async () => {
    listUniverses.mockResolvedValue({ universes: [] });
    renderPage();
    expect(await screen.findByText('No universes yet')).toBeInTheDocument();
  });

  it('renders universe cards', async () => {
    listUniverses.mockResolvedValue({
      universes: [
        {
          id: 'uni-1',
          name: 'Milky Way',
          description: 'A spiral galaxy',
          seed: 7,
          status: 'active',
          access: 'owner',
          created_at: '2026-01-01T00:00:00Z',
          updated_at: '2026-01-02T00:00:00Z',
        },
      ],
    });
    renderPage();
    expect(await screen.findByText('Milky Way')).toBeInTheDocument();
    expect(screen.getByText(/A spiral galaxy/)).toBeInTheDocument();
  });

  it('shows an error banner when loading fails', async () => {
    listUniverses.mockRejectedValue(new ApiError(500, 'internal_error', 'Database unavailable'));
    renderPage();
    await waitFor(() => expect(screen.getByRole('alert')).toHaveTextContent('Database unavailable'));
  });
});

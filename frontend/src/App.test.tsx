import { render, screen } from '@testing-library/react';
import { BrowserRouter } from 'react-router-dom';
import App from './App';
import { AuthProvider } from './context/AuthContext';
import { vi } from 'vitest';

vi.mock('./api', () => ({
  api: {
    me: vi.fn().mockRejectedValue(new Error('no')),
    listUniverses: vi.fn().mockResolvedValue({ universes: [] }),
  }
}));

test('renders login link when logged out', async () => {
  render(<BrowserRouter><AuthProvider><App /></AuthProvider></BrowserRouter>);
  // wait for loading to finish
  expect(await screen.findByText(/Sign in to manage your universes/i)).toBeInTheDocument();
});

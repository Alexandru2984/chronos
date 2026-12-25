import { describe, expect, it, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router-dom';
import { LoginPage, RegisterPage } from './AuthPages';

const login = vi.fn();
const register = vi.fn();

vi.mock('../context/AuthContext', () => ({
  useAuth: () => ({ user: null, loading: false, login, register, logout: vi.fn(), refresh: vi.fn() }),
}));
vi.mock('../context/ThemeContext', () => ({
  useTheme: () => ({ theme: 'dark', toggle: vi.fn(), setTheme: vi.fn() }),
}));

describe('Authentication pages', () => {
  it('submits login credentials', async () => {
    const user = userEvent.setup();
    login.mockResolvedValue(undefined);
    render(<MemoryRouter><LoginPage /></MemoryRouter>);
    await user.type(screen.getByLabelText('Email'), 'user@example.com');
    await user.type(screen.getByLabelText('Password'), 'password123');
    await user.click(screen.getByRole('button', { name: 'Sign in' }));
    expect(login).toHaveBeenCalledWith('user@example.com', 'password123');
  });

  it('shows login errors', async () => {
    const user = userEvent.setup();
    login.mockRejectedValue(new Error('invalid email or password'));
    render(<MemoryRouter><LoginPage /></MemoryRouter>);
    await user.type(screen.getByLabelText('Email'), 'user@example.com');
    await user.type(screen.getByLabelText('Password'), 'wrong');
    await user.click(screen.getByRole('button', { name: 'Sign in' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('invalid email or password');
  });

  it('submits registration form', async () => {
    const user = userEvent.setup();
    register.mockResolvedValue(undefined);
    render(<MemoryRouter><RegisterPage /></MemoryRouter>);
    await user.type(screen.getByLabelText('Display name'), 'Alice');
    await user.type(screen.getByLabelText('Email'), 'alice@example.com');
    await user.type(screen.getByLabelText('Password (8+ characters)'), 'password123');
    await user.click(screen.getByRole('button', { name: 'Create account' }));
    expect(register).toHaveBeenCalledWith('alice@example.com', 'Alice', 'password123');
  });
});

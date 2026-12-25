import { describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { ConfirmDialog, ErrorBanner } from '../components/ui';
import { ConditionBuilder } from '../components/ConditionBuilder';
import { CreateUniversePage } from '../pages/CreateUniversePage';
import { LoginPage } from '../pages/AuthPages';
import { AuthProvider } from '../context/AuthContext';
import { ThemeProvider } from '../context/ThemeContext';

describe('UI Components', () => {
  it('renders ErrorBanner and handles dismiss', () => {
    const onDismiss = vi.fn();
    render(<ErrorBanner message="Simulation error occurred" onDismiss={onDismiss} />);
    expect(screen.getByRole('alert')).toHaveTextContent('Simulation error occurred');
    fireEvent.click(screen.getByText('Dismiss'));
    expect(onDismiss).toHaveBeenCalledTimes(1);
  });

  it('renders ConfirmDialog and triggers confirm/cancel', () => {
    const onConfirm = vi.fn();
    const onCancel = vi.fn();
    render(
      <ConfirmDialog
        open={true}
        title="Delete Universe"
        message="Confirm deletion?"
        onConfirm={onConfirm}
        onCancel={onCancel}
      />,
    );
    expect(screen.getByRole('dialog')).toBeInTheDocument();
    fireEvent.click(screen.getByText('Cancel'));
    expect(onCancel).toHaveBeenCalledTimes(1);
    fireEvent.click(screen.getByText('Confirm'));
    expect(onConfirm).toHaveBeenCalledTimes(1);
  });

  it('allows ConditionBuilder to switch to AND/OR group and add clauses', () => {
    const onChange = vi.fn();
    render(
      <ConditionBuilder
        value={{ scope: 'faction', target_key: 'solaris', field: 'food', operator: 'lt', value: 50 }}
        onChange={onChange}
        factions={[
          {
            stable_key: 'solaris',
            name: 'Solaris',
            population: 100,
            food: 100,
            energy: 100,
            materials: 100,
            technology: 10,
            stability: 500,
            production_modifiers: { food_bp: 10000, energy_bp: 10000, materials_bp: 10000 },
            consumption_modifiers: { food_bp: 10000, energy_bp: 10000 },
          },
        ]}
      />,
    );
    fireEvent.click(screen.getByText('+ Group (AND/OR)'));
    expect(onChange).toHaveBeenCalledWith(
      expect.objectContaining({
        combinator: 'AND',
      }),
    );
  });

  it('navigates Universe Creation Wizard steps and loads 3-civ preset', () => {
    render(
      <MemoryRouter>
        <CreateUniversePage />
      </MemoryRouter>,
    );
    fireEvent.click(screen.getByText('Load 3-Civilization Preset'));
    expect(screen.getByDisplayValue('Tri-System Nexus')).toBeInTheDocument();
    fireEvent.click(screen.getByText(/Next: Simulation Laws/i));
    expect(screen.getByLabelText('Food Production / Pop')).toBeInTheDocument();
    fireEvent.click(screen.getByText(/Next: Factions & Diplomacy/i));
    expect(screen.getByText('Initial Factions (3)')).toBeInTheDocument();
  });

  it('renders LoginPage form fields cleanly', () => {
    render(
      <ThemeProvider>
        <AuthProvider>
          <MemoryRouter>
            <LoginPage />
          </MemoryRouter>
        </AuthProvider>
      </ThemeProvider>,
    );
    expect(screen.getByLabelText('Email or Username')).toBeInTheDocument();
    expect(screen.getByLabelText('Password')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Sign In' })).toBeInTheDocument();
  });
});

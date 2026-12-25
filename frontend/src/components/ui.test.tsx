import { describe, expect, it, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { ConfirmDialog, Tabs } from './ui';

describe('ConfirmDialog', () => {
  it('requires exact confirmation text before enabling destructive action', async () => {
    const user = userEvent.setup();
    const onConfirm = vi.fn();
    render(
      <ConfirmDialog
        open
        title="Delete universe"
        message="This cannot be undone"
        requireText="Alpha"
        onConfirm={onConfirm}
        onCancel={vi.fn()}
      />,
    );
    const button = screen.getByRole('button', { name: 'Confirm' });
    expect(button).toBeDisabled();
    await user.type(screen.getByLabelText('Type "Alpha" to confirm'), 'Alph');
    expect(button).toBeDisabled();
    await user.type(screen.getByLabelText('Type "Alpha" to confirm'), 'a');
    expect(button).toBeEnabled();
    await user.click(button);
    expect(onConfirm).toHaveBeenCalledTimes(1);
  });

  it('closes on Escape', async () => {
    const user = userEvent.setup();
    const onCancel = vi.fn();
    render(<ConfirmDialog open title="Delete" message="Sure?" onConfirm={vi.fn()} onCancel={onCancel} />);
    await user.keyboard('{Escape}');
    expect(onCancel).toHaveBeenCalled();
  });
});

describe('Tabs', () => {
  it('switches selected tab', async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    render(<Tabs tabs={[{ id: 'a', label: 'Alpha' }, { id: 'b', label: 'Beta' }]} active="a" onChange={onChange} />);
    expect(screen.getByRole('tab', { name: 'Alpha' })).toHaveAttribute('aria-selected', 'true');
    await user.click(screen.getByRole('tab', { name: 'Beta' }));
    expect(onChange).toHaveBeenCalledWith('b');
  });
});

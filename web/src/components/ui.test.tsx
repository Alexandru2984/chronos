import { describe, expect, it, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { ConfirmDialog, Modal, ProgressBar } from './ui';

describe('ConfirmDialog', () => {
  it('blocks confirmation until the required name is typed', async () => {
    const user = userEvent.setup();
    const onConfirm = vi.fn();
    render(
      <ConfirmDialog
        open
        title="Delete"
        message="This cannot be undone."
        requireText="My Universe"
        onConfirm={onConfirm}
        onCancel={() => undefined}
      />,
    );
    const confirmButton = screen.getByRole('button', { name: 'Confirm' });
    expect(confirmButton).toBeDisabled();
    await user.type(screen.getByLabelText(/Type/), 'My Universe');
    expect(confirmButton).not.toBeDisabled();
    await user.click(confirmButton);
    expect(onConfirm).toHaveBeenCalledTimes(1);
  });
});

describe('Modal', () => {
  it('closes on Escape', async () => {
    const user = userEvent.setup();
    const onClose = vi.fn();
    render(<Modal open title="Details" onClose={onClose}><p>Content</p></Modal>);
    expect(screen.getByText('Content')).toBeInTheDocument();
    await user.keyboard('{Escape}');
    expect(onClose).toHaveBeenCalled();
  });
});

describe('ProgressBar', () => {
  it('reflects the current value', () => {
    render(<ProgressBar value={25} max={100} />);
    const bar = screen.getByRole('progressbar');
    expect(bar).toHaveAttribute('aria-valuenow', '25');
    expect(bar.firstChild).toHaveStyle({ width: '25%' });
  });
});

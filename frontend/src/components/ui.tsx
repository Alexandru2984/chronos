import {
  useEffect,
  useId,
  useRef,
  useState,
  type ButtonHTMLAttributes,
  type InputHTMLAttributes,
  type KeyboardEvent,
  type ReactNode,
  type SelectHTMLAttributes,
  type TextareaHTMLAttributes,
} from 'react';
import { ApiError } from '../api/client';

type Variant = 'primary' | 'secondary' | 'danger' | 'ghost';

const variants: Record<Variant, string> = {
  primary: 'bg-accent text-accent-ink hover:opacity-90',
  secondary: 'border border-line bg-surface text-ink hover:bg-surface-2',
  danger: 'border border-danger text-danger hover:bg-danger-soft',
  ghost: 'text-muted hover:bg-surface-2 hover:text-ink',
};

export const buttonClass = (variant: Variant = 'secondary', small = false) =>
  `inline-flex items-center justify-center gap-2 rounded-md font-medium cursor-pointer disabled:cursor-not-allowed disabled:opacity-50 ${
    small ? 'px-2.5 py-1 text-xs' : 'px-3.5 py-2 text-sm'
  } ${variants[variant]}`;

export function Button({
  variant = 'secondary',
  small,
  busy,
  className = '',
  children,
  disabled,
  type = 'button',
  ...props
}: ButtonHTMLAttributes<HTMLButtonElement> & { variant?: Variant; small?: boolean; busy?: boolean }) {
  return (
    <button
      type={type}
      className={`${buttonClass(variant, small)} ${className}`}
      disabled={disabled || busy}
      aria-busy={busy || undefined}
      {...props}
    >
      {busy && <Spinner />}
      {children}
    </button>
  );
}

export function Spinner() {
  return (
    <span
      aria-hidden="true"
      className="inline-block size-3.5 animate-spin rounded-full border-2 border-current border-r-transparent motion-reduce:animate-none"
    />
  );
}

export function Loading({ label = 'Loading…' }: { label?: string }) {
  return (
    <div role="status" className="flex items-center justify-center gap-3 p-10 text-sm text-muted">
      <Spinner />
      {label}
    </div>
  );
}

export function ErrorBanner({ error, onRetry }: { error: unknown; onRetry?: (() => void) | undefined }) {
  if (!error) return null;
  const details = error instanceof ApiError ? error.details : [];
  return (
    <div role="alert" className="rounded-md border border-danger bg-danger-soft p-3 text-sm">
      <p className="font-medium">{error instanceof Error ? error.message : 'Something went wrong.'}</p>
      {details.length > 0 && (
        <ul className="mt-1 list-disc pl-5">
          {details.map((d, i) => (
            <li key={i}>
              <code>{d.field}</code>: {d.message}
            </li>
          ))}
        </ul>
      )}
      {onRetry && (
        <Button small className="mt-2" onClick={onRetry}>
          Try again
        </Button>
      )}
    </div>
  );
}

export function EmptyState({ title, children }: { title: string; children?: ReactNode }) {
  return (
    <div className="rounded-xl border border-dashed border-line p-8 text-center">
      <p className="font-medium">{title}</p>
      {children && <div className="mt-2 text-sm text-muted">{children}</div>}
    </div>
  );
}

export function Badge({ children, tone = 'neutral' }: { children: ReactNode; tone?: 'neutral' | 'accent' | 'danger' | 'good' }) {
  const tones = {
    neutral: 'bg-surface-2 text-muted',
    accent: 'bg-accent-soft text-ink',
    danger: 'bg-danger-soft text-danger',
    good: 'bg-surface-2 text-good',
  };
  return <span className={`inline-flex items-center rounded-full px-2 py-0.5 text-xs font-medium ${tones[tone]}`}>{children}</span>;
}

export function PageHeader({ title, children, actions }: { title: ReactNode; children?: ReactNode; actions?: ReactNode }) {
  return (
    <header className="mb-5 flex flex-wrap items-start justify-between gap-3">
      <div className="min-w-0">
        <h1 className="text-2xl font-semibold break-words">{title}</h1>
        {children && <div className="mt-1 text-sm text-muted">{children}</div>}
      </div>
      {actions && <div className="flex flex-wrap gap-2">{actions}</div>}
    </header>
  );
}

interface FieldProps {
  label: string;
  hint?: string | undefined;
  error?: string | undefined;
  className?: string;
  children: (props: { id: string; 'aria-describedby'?: string | undefined; 'aria-invalid'?: boolean | undefined }) => ReactNode;
}

export function Field({ label, hint, error, className = '', children }: FieldProps) {
  const id = useId();
  const describedBy = error ? `${id}-error` : hint ? `${id}-hint` : undefined;
  return (
    <div className={`min-w-0 ${className}`}>
      <label htmlFor={id} className="mb-1 block text-sm font-medium">
        {label}
      </label>
      {children({ id, 'aria-describedby': describedBy, 'aria-invalid': error ? true : undefined })}
      {hint && !error && (
        <p id={`${id}-hint`} className="mt-1 text-xs text-muted">
          {hint}
        </p>
      )}
      {error && (
        <p id={`${id}-error`} className="mt-1 text-xs text-danger">
          {error}
        </p>
      )}
    </div>
  );
}

type Labelled = { label: string; hint?: string; error?: string | undefined; wrapperClassName?: string };

export function TextField({ label, hint, error, wrapperClassName, ...props }: InputHTMLAttributes<HTMLInputElement> & Labelled) {
  return (
    <Field label={label} hint={hint} error={error} className={wrapperClassName ?? ''}>
      {(a11y) => <input className="control" {...a11y} {...props} />}
    </Field>
  );
}

export function TextAreaField({ label, hint, error, wrapperClassName, ...props }: TextareaHTMLAttributes<HTMLTextAreaElement> & Labelled) {
  return (
    <Field label={label} hint={hint} error={error} className={wrapperClassName ?? ''}>
      {(a11y) => <textarea className="control" rows={2} {...a11y} {...props} />}
    </Field>
  );
}

export function SelectField({ label, hint, error, wrapperClassName, children, ...props }: SelectHTMLAttributes<HTMLSelectElement> & Labelled) {
  return (
    <Field label={label} hint={hint} error={error} className={wrapperClassName ?? ''}>
      {(a11y) => (
        <select className="control" {...a11y} {...props}>
          {children}
        </select>
      )}
    </Field>
  );
}

interface IntFieldProps extends Omit<Labelled, 'error'> {
  value: number;
  onChange: (value: number) => void;
  min?: number;
  max?: number;
  disabled?: boolean;
}

/**
 * Integer input. The text is kept locally so partial input such as "-" can be
 * typed; only whole numbers inside the range are reported.
 */
export function IntField({ label, hint, value, onChange, min = 0, max = 1e15, disabled, wrapperClassName }: IntFieldProps) {
  const [text, setText] = useState(String(value));
  const reported = useRef(value);
  useEffect(() => {
    if (value !== reported.current) {
      reported.current = value;
      setText(String(value));
    }
  }, [value]);

  const parsed = /^-?\d+$/.test(text.trim()) ? Number(text) : NaN;
  const error = Number.isNaN(parsed)
    ? 'Enter a whole number'
    : parsed < min || parsed > max
      ? `Must be between ${min.toLocaleString('en-US')} and ${max.toLocaleString('en-US')}`
      : undefined;

  return (
    <Field label={label} hint={hint} error={error} className={wrapperClassName ?? ''}>
      {(a11y) => (
        <input
          className="control tabular-nums"
          inputMode="numeric"
          {...a11y}
          disabled={disabled}
          value={text}
          onChange={(e) => {
            setText(e.target.value);
            const next = Number(e.target.value);
            // Out-of-range numbers are still reported so the server rejects a
            // save instead of silently keeping the old value.
            if (/^-?\d+$/.test(e.target.value.trim()) && Number.isSafeInteger(next)) {
              reported.current = next;
              onChange(next);
            }
          }}
          onBlur={() => {
            if (Number.isNaN(parsed)) setText(String(value));
          }}
        />
      )}
    </Field>
  );
}

interface ModalProps {
  title: string;
  open: boolean;
  onClose: () => void;
  children: ReactNode;
  wide?: boolean;
}

/** A native modal dialog: focus is trapped and Escape closes it. */
export function Modal({ title, open, onClose, children, wide }: ModalProps) {
  const ref = useRef<HTMLDialogElement>(null);
  const titleId = useId();
  useEffect(() => {
    const dialog = ref.current;
    if (!dialog) return;
    if (open && !dialog.open) dialog.showModal();
    if (!open && dialog.open) dialog.close();
  }, [open]);
  if (!open) return null;
  return (
    <dialog
      ref={ref}
      aria-labelledby={titleId}
      onCancel={(e) => {
        e.preventDefault();
        onClose();
      }}
      className={`m-auto max-h-[90dvh] w-[calc(100%-2rem)] overflow-y-auto rounded-xl border border-line bg-surface p-5 text-ink ${
        wide ? 'max-w-3xl' : 'max-w-md'
      }`}
    >
      <div className="mb-4 flex items-start justify-between gap-3">
        <h2 id={titleId} className="text-lg font-semibold">
          {title}
        </h2>
        <Button variant="ghost" small onClick={onClose} aria-label="Close dialog">
          ✕
        </Button>
      </div>
      {children}
    </dialog>
  );
}

interface ConfirmProps {
  open: boolean;
  title: string;
  message: ReactNode;
  confirmLabel: string;
  /** When set, the user must type this text before confirming. */
  typeToConfirm?: string;
  onConfirm: () => Promise<unknown>;
  onClose: () => void;
}

export function ConfirmDialog({ open, title, message, confirmLabel, typeToConfirm, onConfirm, onClose }: ConfirmProps) {
  const [typed, setTyped] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>();
  useEffect(() => {
    if (open) {
      setTyped('');
      setError(undefined);
    }
  }, [open]);

  return (
    <Modal title={title} open={open} onClose={onClose}>
      <form
        onSubmit={async (e) => {
          e.preventDefault();
          setBusy(true);
          setError(undefined);
          try {
            await onConfirm();
            onClose();
          } catch (failure) {
            setError(failure);
          } finally {
            setBusy(false);
          }
        }}
        className="space-y-4"
      >
        <div className="text-sm">{message}</div>
        {typeToConfirm !== undefined && (
          <TextField label={`Type “${typeToConfirm}” to confirm`} value={typed} onChange={(e) => setTyped(e.target.value)} autoComplete="off" />
        )}
        <ErrorBanner error={error} />
        <div className="flex justify-end gap-2">
          <Button onClick={onClose}>Cancel</Button>
          <Button type="submit" variant="danger" busy={busy} disabled={typeToConfirm !== undefined && typed !== typeToConfirm}>
            {confirmLabel}
          </Button>
        </div>
      </form>
    </Modal>
  );
}

/** Accessible tabs with arrow-key navigation. */
export function Tabs({ tabs, active, onChange }: { tabs: { id: string; label: string }[]; active: string; onChange: (id: string) => void }) {
  const move = (event: KeyboardEvent<HTMLDivElement>) => {
    const offset = event.key === 'ArrowRight' ? 1 : event.key === 'ArrowLeft' ? -1 : 0;
    if (!offset) return;
    event.preventDefault();
    const index = tabs.findIndex((t) => t.id === active);
    const next = tabs[(index + offset + tabs.length) % tabs.length];
    if (next) {
      onChange(next.id);
      event.currentTarget.querySelector<HTMLButtonElement>(`[data-tab="${next.id}"]`)?.focus();
    }
  };
  return (
    <div role="tablist" className="mb-4 flex gap-1 overflow-x-auto border-b border-line" onKeyDown={move}>
      {tabs.map((tab) => (
        <button
          key={tab.id}
          type="button"
          role="tab"
          data-tab={tab.id}
          id={`tab-${tab.id}`}
          aria-selected={active === tab.id}
          aria-controls={`panel-${tab.id}`}
          tabIndex={active === tab.id ? 0 : -1}
          onClick={() => onChange(tab.id)}
          className={`-mb-px cursor-pointer whitespace-nowrap border-b-2 px-3 py-2 text-sm font-medium ${
            active === tab.id ? 'border-accent text-ink' : 'border-transparent text-muted hover:text-ink'
          }`}
        >
          {tab.label}
        </button>
      ))}
    </div>
  );
}

export function TabPanel({ id, active, children }: { id: string; active: string; children: ReactNode }) {
  if (id !== active) return null;
  return (
    <div role="tabpanel" id={`panel-${id}`} aria-labelledby={`tab-${id}`}>
      {children}
    </div>
  );
}

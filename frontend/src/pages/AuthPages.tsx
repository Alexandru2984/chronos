import { useState, type FormEvent } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { useAuth } from '../context/AuthContext';
import { useTheme } from '../context/ThemeContext';
import { Alert, Field, Panel } from '../components/ui';

function AuthShell({ children, title, subtitle }: { children: React.ReactNode; title: string; subtitle: string }) {
  const { theme, toggle } = useTheme();
  return (
    <div className="min-h-screen flex items-center justify-center p-4">
      <div className="w-full max-w-md space-y-5">
        <div className="flex items-center justify-between">
          <div className="flex items-center gap-2">
            <span className="inline-flex h-9 w-9 items-center justify-center rounded-lg font-black" style={{ background: 'var(--accent)', color: '#042f2e' }}>C</span>
            <span className="text-xl font-extrabold tracking-tight">CHRONOS</span>
          </div>
          <button className="ch-btn text-xs" onClick={toggle}>{theme === 'dark' ? 'Light' : 'Dark'}</button>
        </div>
        <Panel className="p-6">
          <h1 className="text-xl font-bold">{title}</h1>
          <p className="text-sm mt-1 mb-5" style={{ color: 'var(--muted)' }}>{subtitle}</p>
          {children}
        </Panel>
      </div>
    </div>
  );
}

export function LoginPage() {
  const { login } = useAuth();
  const navigate = useNavigate();
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setError('');
    setBusy(true);
    try {
      await login(email, password);
      navigate('/');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Login failed');
    } finally {
      setBusy(false);
    }
  };

  return (
    <AuthShell title="Sign in" subtitle="Enter your credentials to explore your universes and timelines.">
      <form onSubmit={(e) => void submit(e)} className="space-y-4">
        {error && <Alert kind="error">{error}</Alert>}
        <Field label="Email" htmlFor="login-email">
          <input id="login-email" type="email" autoComplete="email" required className="ch-input" value={email} onChange={(e) => setEmail(e.target.value)} />
        </Field>
        <Field label="Password" htmlFor="login-password">
          <input id="login-password" type="password" autoComplete="current-password" required className="ch-input" value={password} onChange={(e) => setPassword(e.target.value)} />
        </Field>
        <button className="ch-btn ch-btn-primary w-full" type="submit" disabled={busy}>
          {busy ? 'Signing in…' : 'Sign in'}
        </button>
        <p className="text-sm text-center" style={{ color: 'var(--muted)' }}>
          New here? <Link to="/register" style={{ color: 'var(--accent-text)' }}>Create an account</Link>
        </p>
      </form>
    </AuthShell>
  );
}

export function RegisterPage() {
  const { register } = useAuth();
  const navigate = useNavigate();
  const [email, setEmail] = useState('');
  const [displayName, setDisplayName] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setError('');
    setBusy(true);
    try {
      await register(email, displayName, password);
      navigate('/');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Registration failed');
    } finally {
      setBusy(false);
    }
  };

  return (
    <AuthShell title="Create your account" subtitle="Build fictional worlds and branch their histories.">
      <form onSubmit={(e) => void submit(e)} className="space-y-4">
        {error && <Alert kind="error">{error}</Alert>}
        <Field label="Display name" htmlFor="reg-name">
          <input id="reg-name" required className="ch-input" value={displayName} onChange={(e) => setDisplayName(e.target.value)} />
        </Field>
        <Field label="Email" htmlFor="reg-email">
          <input id="reg-email" type="email" autoComplete="email" required className="ch-input" value={email} onChange={(e) => setEmail(e.target.value)} />
        </Field>
        <Field label="Password (8+ characters)" htmlFor="reg-password">
          <input id="reg-password" type="password" autoComplete="new-password" required minLength={8} className="ch-input" value={password} onChange={(e) => setPassword(e.target.value)} />
        </Field>
        <button className="ch-btn ch-btn-primary w-full" type="submit" disabled={busy}>
          {busy ? 'Creating account…' : 'Create account'}
        </button>
        <p className="text-sm text-center" style={{ color: 'var(--muted)' }}>
          Already have an account? <Link to="/login" style={{ color: 'var(--accent-text)' }}>Sign in</Link>
        </p>
      </form>
    </AuthShell>
  );
}

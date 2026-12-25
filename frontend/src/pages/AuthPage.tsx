import { useState, type FormEvent } from 'react';
import { Link, Navigate, useLocation } from 'react-router-dom';
import { useAuth } from '../auth';
import { Button, ErrorBanner, Loading, TextField } from '../components/ui';

export function AuthPage({ mode }: { mode: 'login' | 'register' }) {
  const { user, loading, login, register } = useAuth();
  const location = useLocation();
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [displayName, setDisplayName] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>();
  const registering = mode === 'register';

  if (loading) return <Loading />;
  if (user) {
    const from = (location.state as { from?: string } | null)?.from;
    return <Navigate to={from?.startsWith('/') && !from.startsWith('//') ? from : '/'} replace />;
  }

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    setBusy(true);
    setError(undefined);
    try {
      if (registering) await register(email, password, displayName);
      else await login(email, password);
    } catch (failure) {
      setError(failure);
      setBusy(false);
    }
  };

  return (
    <main className="mx-auto flex min-h-dvh max-w-sm flex-col justify-center px-4 py-10">
      <div className="mb-6 text-center">
        <img src="/favicon.svg" alt="" className="mx-auto mb-3 size-12" />
        <h1 className="text-2xl font-semibold">{registering ? 'Create your account' : 'Sign in to Chronos'}</h1>
        <p className="mt-1 text-sm text-muted">Build worlds, run their histories, and branch what could have been.</p>
      </div>
      <form onSubmit={submit} className="card space-y-4" key={mode}>
        {registering && (
          <TextField label="Display name" required maxLength={80} autoComplete="name" value={displayName} onChange={(e) => setDisplayName(e.target.value)} />
        )}
        <TextField label="Email" type="email" required autoComplete="email" value={email} onChange={(e) => setEmail(e.target.value)} />
        <TextField
          label="Password"
          type="password"
          required
          minLength={registering ? 10 : undefined}
          maxLength={128}
          hint={registering ? 'At least 10 characters' : ''}
          autoComplete={registering ? 'new-password' : 'current-password'}
          value={password}
          onChange={(e) => setPassword(e.target.value)}
        />
        <ErrorBanner error={error} />
        <Button type="submit" variant="primary" busy={busy} className="w-full">
          {registering ? 'Create account' : 'Sign in'}
        </Button>
      </form>
      <p className="mt-4 text-center text-sm text-muted">
        {registering ? 'Already registered? ' : 'New here? '}
        <Link className="text-accent underline" to={registering ? '/login' : '/register'} state={location.state}>
          {registering ? 'Sign in' : 'Create an account'}
        </Link>
      </p>
    </main>
  );
}

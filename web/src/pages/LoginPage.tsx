import { useState, type FormEvent } from 'react';
import { Link, useLocation, useNavigate } from 'react-router-dom';
import { useAuth } from '../context/AuthContext';
import { ApiError } from '../api/client';

export function LoginPage() {
  const { login } = useAuth();
  const navigate = useNavigate();
  const location = useLocation();
  const [loginId, setLoginId] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  const onSubmit = async (e: FormEvent) => {
    e.preventDefault();
    setError('');
    setBusy(true);
    try {
      await login(loginId.trim(), password);
      const from = (location.state as { from?: string } | null)?.from ?? '/';
      navigate(from, { replace: true });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Login failed');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="flex min-h-[70vh] items-center justify-center">
      <div className="card w-full max-w-sm">
        <h1 className="mb-1 text-lg font-semibold text-slate-900 dark:text-white">Sign in</h1>
        <p className="mb-4 text-sm text-slate-500 dark:text-slate-400">Continue to your universes.</p>
        <form onSubmit={onSubmit} className="flex flex-col gap-3">
          <div>
            <label className="label" htmlFor="login">Email or username</label>
            <input id="login" className="input" value={loginId} onChange={(e) => setLoginId(e.target.value)} autoComplete="username" required />
          </div>
          <div>
            <label className="label" htmlFor="password">Password</label>
            <input id="password" type="password" className="input" value={password} onChange={(e) => setPassword(e.target.value)} autoComplete="current-password" required />
          </div>
          {error ? <p className="text-sm text-rose-600 dark:text-rose-400" role="alert">{error}</p> : null}
          <button className="btn-primary" type="submit" disabled={busy}>
            {busy ? 'Signing in…' : 'Sign in'}
          </button>
        </form>
        <p className="mt-4 text-center text-sm text-slate-500 dark:text-slate-400">
          No account? <Link to="/register" className="text-accent-600 hover:underline dark:text-accent-300">Register</Link>
        </p>
      </div>
    </div>
  );
}

import { FormEvent, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { useAuth } from '../context/AuthContext';

export default function LoginPage() {
  const { login, user } = useAuth();
  const nav = useNavigate();
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  if (user) { nav('/'); }
  const onSubmit = async (e: FormEvent) => {
    e.preventDefault(); setError(''); setBusy(true);
    try { await login(email, password); nav('/'); }
    catch (err: any) { setError(err.message || 'Login failed'); }
    finally { setBusy(false); }
  };
  return (
    <div className="max-w-md mx-auto mt-10 card p-6">
      <h1 className="text-2xl font-semibold mb-1">Welcome back</h1>
      <p className="text-sm text-slate-500 mb-6">Sign in to manage your universes.</p>
      {error && <div className="mb-4 rounded-md bg-rose-50 text-rose-700 border border-rose-200 px-3 py-2 text-sm">{error}</div>}
      <form onSubmit={onSubmit} className="space-y-4">
        <div><label className="label" htmlFor="email">Email</label><input id="email" className="input" type="email" value={email} onChange={e=>setEmail(e.target.value)} required /></div>
        <div><label className="label" htmlFor="password">Password</label><input id="password" className="input" type="password" value={password} onChange={e=>setPassword(e.target.value)} required /></div>
        <button className="btn-primary w-full" disabled={busy} type="submit">{busy ? 'Signing in...' : 'Sign in'}</button>
      </form>
      <p className="text-sm text-slate-500 mt-4">No account? <Link to="/register" className="text-brand-600 hover:underline">Create one</Link></p>
    </div>
  );
}

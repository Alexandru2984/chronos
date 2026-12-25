import { FormEvent, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { useAuth } from '../context/AuthContext';

export default function RegisterPage() {
  const { register, user } = useAuth();
  const nav = useNavigate();
  const [displayName, setDisplayName] = useState('');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  if (user) { nav('/'); }
  const onSubmit = async (e: FormEvent) => {
    e.preventDefault(); setError(''); setBusy(true);
    try { await register(email, displayName, password); nav('/'); }
    catch (err: any) { setError(err.message || 'Registration failed'); }
    finally { setBusy(false); }
  };
  return (
    <div className="max-w-md mx-auto mt-10 card p-6">
      <h1 className="text-2xl font-semibold mb-1">Create your account</h1>
      <p className="text-sm text-slate-500 mb-6">Start building alternate histories.</p>
      {error && <div className="mb-4 rounded-md bg-rose-50 text-rose-700 border border-rose-200 px-3 py-2 text-sm">{error}</div>}
      <form onSubmit={onSubmit} className="space-y-4">
        <div><label className="label" htmlFor="name">Display name</label><input id="name" className="input" value={displayName} onChange={e=>setDisplayName(e.target.value)} required /></div>
        <div><label className="label" htmlFor="email">Email</label><input id="email" className="input" type="email" value={email} onChange={e=>setEmail(e.target.value)} required /></div>
        <div><label className="label" htmlFor="password">Password</label><input id="password" className="input" type="password" value={password} onChange={e=>setPassword(e.target.value)} minLength={8} required /><p className="text-xs text-slate-500 mt-1">At least 8 characters.</p></div>
        <button className="btn-primary w-full" disabled={busy} type="submit">{busy ? 'Creating account...' : 'Create account'}</button>
      </form>
      <p className="text-sm text-slate-500 mt-4">Already have an account? <Link to="/login" className="text-brand-600 hover:underline">Sign in</Link></p>
    </div>
  );
}

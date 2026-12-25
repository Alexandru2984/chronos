import { useState } from 'react';
import { useAuth } from '../context/AuthContext';
import { useTheme } from '../context/ThemeContext';
import { ApiError } from '../api/client';
import { ErrorState } from '../components/ui';

export function SettingsPage() {
  const { user, updateProfile } = useAuth();
  const { theme, toggle } = useTheme();
  const [displayName, setDisplayName] = useState(user?.display_name ?? '');
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [busy, setBusy] = useState(false);

  if (!user) return null;

  const save = async () => {
    setBusy(true);
    setError('');
    setNotice('');
    try {
      await updateProfile(displayName.trim());
      setNotice('Profile saved.');
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Save failed');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="mx-auto flex max-w-xl flex-col gap-4">
      <h1 className="text-xl font-semibold text-slate-900 dark:text-white">Account settings</h1>

      <section className="card flex flex-col gap-3">
        <h2 className="text-base font-semibold text-slate-900 dark:text-white">Profile</h2>
        <div>
          <label className="label">Email</label>
          <input className="input" value={user.email} disabled />
        </div>
        <div>
          <label className="label">Username</label>
          <input className="input" value={user.username} disabled />
        </div>
        <div>
          <label className="label" htmlFor="display">Display name</label>
          <input id="display" className="input" value={displayName} maxLength={100} onChange={(e) => setDisplayName(e.target.value)} />
        </div>
        {error ? <ErrorState message={error} /> : null}
        {notice ? <p className="text-sm text-emerald-600 dark:text-emerald-400">{notice}</p> : null}
        <div className="flex justify-end">
          <button className="btn-primary" onClick={() => void save()} disabled={busy}>{busy ? 'Saving…' : 'Save profile'}</button>
        </div>
      </section>

      <section className="card flex items-center justify-between gap-3">
        <div>
          <h2 className="text-base font-semibold text-slate-900 dark:text-white">Appearance</h2>
          <p className="text-sm text-slate-500 dark:text-slate-400">Currently using the {theme} theme.</p>
        </div>
        <button className="btn-secondary" onClick={toggle}>Switch to {theme === 'dark' ? 'light' : 'dark'}</button>
      </section>
    </div>
  );
}

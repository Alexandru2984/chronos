import { useState, type FormEvent } from 'react';
import { useNavigate } from 'react-router-dom';
import { api } from '../api/client';
import { Alert, Field, PageHeader, Panel } from '../components/ui';
import { useAuth } from '../context/AuthContext';
import { useTheme } from '../context/ThemeContext';

export function SettingsPage() {
  const { user, refresh, logout } = useAuth();
  const { theme, setTheme } = useTheme();
  const navigate = useNavigate();
  const [displayName, setDisplayName] = useState(user?.display_name ?? '');
  const [currentPassword, setCurrentPassword] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [busy, setBusy] = useState(false);

  const save = async (e: FormEvent) => {
    e.preventDefault();
    setError('');
    setNotice('');
    setBusy(true);
    try {
      await api.updateProfile({
        display_name: displayName,
        ...(password ? { current_password: currentPassword, password } : {}),
      });
      await refresh();
      setNotice('Profile updated.');
      setPassword('');
      setCurrentPassword('');
      if (password) {
        await logout();
        navigate('/login');
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not update profile');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="max-w-2xl">
      <PageHeader title="Settings" subtitle="Your profile, appearance and security." />
      {error && <div className="mb-4"><Alert kind="error">{error}</Alert></div>}
      {notice && <div className="mb-4"><Alert kind="success">{notice}</Alert></div>}
      <Panel className="space-y-4 mb-5">
        <h2 className="text-lg font-bold">Profile</h2>
        <form onSubmit={(e) => void save(e)} className="space-y-4">
          <Field label="Email" htmlFor="set-email">
            <input id="set-email" className="ch-input" value={user?.email ?? ''} disabled />
          </Field>
          <Field label="Display name" htmlFor="set-name">
            <input id="set-name" className="ch-input" value={displayName} onChange={(e) => setDisplayName(e.target.value)} />
          </Field>
          <div className="grid gap-3 sm:grid-cols-2">
            <Field label="Current password (to change)" htmlFor="set-current">
              <input id="set-current" type="password" className="ch-input" value={currentPassword} onChange={(e) => setCurrentPassword(e.target.value)} />
            </Field>
            <Field label="New password" htmlFor="set-new">
              <input id="set-new" type="password" className="ch-input" value={password} onChange={(e) => setPassword(e.target.value)} />
            </Field>
          </div>
          <button className="ch-btn ch-btn-primary" type="submit" disabled={busy}>{busy ? 'Saving…' : 'Save changes'}</button>
        </form>
      </Panel>
      <Panel className="space-y-3">
        <h2 className="text-lg font-bold">Appearance</h2>
        <div className="flex gap-2">
          <button className="ch-btn" style={{ background: theme === 'light' ? 'var(--accent-soft)' : undefined }} onClick={() => setTheme('light')}>Light</button>
          <button className="ch-btn" style={{ background: theme === 'dark' ? 'var(--accent-soft)' : undefined }} onClick={() => setTheme('dark')}>Dark</button>
        </div>
      </Panel>
    </div>
  );
}

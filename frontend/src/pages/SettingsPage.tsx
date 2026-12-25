import { useState, type FormEvent } from 'react';
import { api } from '../api/client';
import type { User } from '../api/types';
import { useAuth } from '../auth';
import { Button, ErrorBanner, PageHeader, SelectField, TextField } from '../components/ui';
import { formatDate } from '../lib/format';
import { useTheme, type ThemePreference } from '../theme';

export default function SettingsPage() {
  const { user, setUser } = useAuth();
  const { preference, set } = useTheme();
  const [displayName, setDisplayName] = useState(user?.displayName ?? '');
  const [profile, setProfile] = useState<{ ok?: boolean; error?: unknown }>({});
  const [currentPassword, setCurrentPassword] = useState('');
  const [newPassword, setNewPassword] = useState('');
  const [password, setPassword] = useState<{ ok?: boolean; error?: unknown }>({});

  const saveProfile = async (event: FormEvent) => {
    event.preventDefault();
    try {
      setUser(await api.patch<User>('/auth/me', { displayName }));
      setProfile({ ok: true });
    } catch (error) {
      setProfile({ error });
    }
  };
  const savePassword = async (event: FormEvent) => {
    event.preventDefault();
    try {
      await api.post('/auth/password', { currentPassword, newPassword });
      setCurrentPassword('');
      setNewPassword('');
      setPassword({ ok: true });
    } catch (error) {
      setPassword({ error });
    }
  };

  return (
    <>
      <PageHeader title="Settings">
        {user?.email} · member since {user && formatDate(user.createdAt)}
      </PageHeader>
      <div className="grid max-w-3xl gap-4 md:grid-cols-2">
        <form onSubmit={saveProfile} className="card space-y-3" aria-label="Profile">
          <h2 className="font-semibold">Profile</h2>
          <TextField label="Display name" required maxLength={80} value={displayName} onChange={(e) => setDisplayName(e.target.value)} />
          <ErrorBanner error={profile.error} />
          <p role="status" className="text-sm text-good">
            {profile.ok ? 'Profile saved.' : ''}
          </p>
          <Button type="submit" variant="primary">
            Save profile
          </Button>
        </form>
        <div className="card space-y-3">
          <h2 className="font-semibold">Appearance</h2>
          <SelectField label="Theme" value={preference} onChange={(e) => set(e.target.value as ThemePreference)}>
            <option value="system">Match the system</option>
            <option value="light">Light</option>
            <option value="dark">Dark</option>
          </SelectField>
        </div>
        <form onSubmit={savePassword} className="card space-y-3 md:col-span-2" aria-label="Password">
          <h2 className="font-semibold">Change password</h2>
          <div className="grid gap-3 sm:grid-cols-2">
            <TextField label="Current password" type="password" required autoComplete="current-password" value={currentPassword} onChange={(e) => setCurrentPassword(e.target.value)} />
            <TextField label="New password" type="password" required minLength={10} maxLength={128} autoComplete="new-password" hint="At least 10 characters" value={newPassword} onChange={(e) => setNewPassword(e.target.value)} />
          </div>
          <ErrorBanner error={password.error} />
          <p role="status" className="text-sm text-good">
            {password.ok ? 'Password changed. Other devices have been signed out.' : ''}
          </p>
          <Button type="submit" variant="primary">
            Change password
          </Button>
        </form>
      </div>
    </>
  );
}

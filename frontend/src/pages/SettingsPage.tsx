import { useState, type FormEvent } from 'react';
import { useNavigate } from 'react-router-dom';
import { api, errorMessage } from '../api/client';
import { useAuth } from '../auth/AuthContext';
import { useTheme } from '../theme/ThemeContext';
import { useToast } from '../components/Toast';
import {
  Button,
  Card,
  InlineError,
  InlineSuccess,
  Input,
  PageHeader,
} from '../components/ui';
import { formatDateTime } from '../lib/format';

export function SettingsPage() {
  const { user, setUser, logout } = useAuth();
  const { theme, setTheme } = useTheme();
  const { notify } = useToast();
  const navigate = useNavigate();

  const [displayName, setDisplayName] = useState(user?.display_name ?? '');
  const [profileError, setProfileError] = useState<string | null>(null);
  const [profileSuccess, setProfileSuccess] = useState<string | null>(null);
  const [profileSaving, setProfileSaving] = useState(false);

  const [currentPassword, setCurrentPassword] = useState('');
  const [newPassword, setNewPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [passwordError, setPasswordError] = useState<string | null>(null);
  const [passwordSuccess, setPasswordSuccess] = useState<string | null>(null);
  const [passwordSaving, setPasswordSaving] = useState(false);

  if (!user) return null;

  const saveProfile = async (e: FormEvent) => {
    e.preventDefault();
    setProfileError(null);
    setProfileSuccess(null);
    if (!displayName.trim()) {
      setProfileError('Display name is required.');
      return;
    }
    setProfileSaving(true);
    try {
      const res = await api.auth.updateProfile({ display_name: displayName.trim() });
      setUser(res.user);
      setDisplayName(res.user.display_name);
      setProfileSuccess('Profile updated.');
      notify('Profile updated', 'success');
    } catch (err) {
      setProfileError(errorMessage(err));
    } finally {
      setProfileSaving(false);
    }
  };

  const changePassword = async (e: FormEvent) => {
    e.preventDefault();
    setPasswordError(null);
    setPasswordSuccess(null);
    if (!currentPassword) {
      setPasswordError('Current password is required.');
      return;
    }
    if (newPassword.length < 8) {
      setPasswordError('New password must be at least 8 characters.');
      return;
    }
    if (newPassword !== confirmPassword) {
      setPasswordError('New passwords do not match.');
      return;
    }
    setPasswordSaving(true);
    try {
      await api.auth.changePassword({ current_password: currentPassword, new_password: newPassword });
      setCurrentPassword('');
      setNewPassword('');
      setConfirmPassword('');
      setPasswordSuccess('Password changed. Other sessions were signed out.');
      notify('Password changed', 'success');
    } catch (err) {
      setPasswordError(errorMessage(err));
    } finally {
      setPasswordSaving(false);
    }
  };

  const signOut = async () => {
    await logout();
    navigate('/login');
  };

  return (
    <div className="mx-auto max-w-3xl space-y-5">
      <PageHeader title="Settings" description="Manage your profile, credentials, appearance, and session." />

      <Card>
        <h2 className="text-base font-semibold">Profile</h2>
        <p className="mt-0.5 text-sm text-slate-500 dark:text-slate-400">Your account identity across Chronos.</p>
        <form onSubmit={(e) => void saveProfile(e)} className="mt-4 space-y-4">
          <InlineError message={profileError} />
          <InlineSuccess message={profileSuccess} />
          <Input label="Email" value={user.email} disabled />
          <Input
            label="Display name"
            value={displayName}
            maxLength={80}
            onChange={(e) => setDisplayName(e.target.value)}
            required
          />
          <div className="flex flex-wrap items-center justify-between gap-2">
            <p className="text-xs text-slate-400">
              Member since {formatDateTime(user.created_at)} · user ID <span className="font-mono">{user.id.slice(0, 8)}</span>
            </p>
            <Button type="submit" loading={profileSaving}>
              Save profile
            </Button>
          </div>
        </form>
      </Card>

      <Card>
        <h2 className="text-base font-semibold">Password</h2>
        <p className="mt-0.5 text-sm text-slate-500 dark:text-slate-400">
          Changing your password signs out all other sessions while keeping this one active.
        </p>
        <form onSubmit={(e) => void changePassword(e)} className="mt-4 space-y-4" noValidate>
          <InlineError message={passwordError} />
          <InlineSuccess message={passwordSuccess} />
          <Input
            label="Current password"
            type="password"
            autoComplete="current-password"
            value={currentPassword}
            onChange={(e) => setCurrentPassword(e.target.value)}
            required
          />
          <div className="grid gap-4 sm:grid-cols-2">
            <Input
              label="New password"
              type="password"
              autoComplete="new-password"
              value={newPassword}
              hint="8–72 characters."
              onChange={(e) => setNewPassword(e.target.value)}
              required
            />
            <Input
              label="Confirm new password"
              type="password"
              autoComplete="new-password"
              value={confirmPassword}
              onChange={(e) => setConfirmPassword(e.target.value)}
              required
            />
          </div>
          <div className="flex justify-end">
            <Button type="submit" loading={passwordSaving}>
              Change password
            </Button>
          </div>
        </form>
      </Card>

      <Card>
        <h2 className="text-base font-semibold">Appearance</h2>
        <p className="mt-0.5 text-sm text-slate-500 dark:text-slate-400">Choose how Chronos looks on this device.</p>
        <div className="mt-3 flex gap-2" role="group" aria-label="Theme selection">
          <Button variant={theme === 'light' ? 'primary' : 'outline'} onClick={() => setTheme('light')}>
            Light
          </Button>
          <Button variant={theme === 'dark' ? 'primary' : 'outline'} onClick={() => setTheme('dark')}>
            Dark
          </Button>
        </div>
      </Card>

      <Card className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-base font-semibold">Session</h2>
          <p className="mt-0.5 text-sm text-slate-500 dark:text-slate-400">
            Signed in as {user.email}. Sessions are stored server-side with hashed tokens.
          </p>
        </div>
        <Button variant="danger" onClick={() => void signOut()}>
          Sign out
        </Button>
      </Card>
    </div>
  );
}

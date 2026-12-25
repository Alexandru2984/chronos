import React, { useState } from 'react';
import { KeyRound, Moon, Save, Sun, User as UserIcon } from 'lucide-react';
import { api } from '../api/client';
import { useAuth } from '../context/AuthContext';
import { useTheme } from '../context/ThemeContext';

export function UserSettingsPage() {
  const { user, refreshUser } = useAuth();
  const { theme, setTheme } = useTheme();

  const [displayName, setDisplayName] = useState(user?.display_name ?? '');
  const [profileBusy, setProfileBusy] = useState(false);
  const [profileMsg, setProfileMsg] = useState('');
  const [profileErr, setProfileErr] = useState('');

  const [currentPassword, setCurrentPassword] = useState('');
  const [newPassword, setNewPassword] = useState('');
  const [pwBusy, setPwBusy] = useState(false);
  const [pwMsg, setPwMsg] = useState('');
  const [pwErr, setPwErr] = useState('');

  const handleSaveProfile = async (e: React.FormEvent) => {
    e.preventDefault();
    setProfileErr('');
    setProfileMsg('');
    setProfileBusy(true);
    try {
      await api.updateProfile({ display_name: displayName.trim(), theme });
      await refreshUser();
      setProfileMsg('Profile and theme preference saved.');
    } catch (err) {
      setProfileErr(err instanceof Error ? err.message : 'Failed to update profile');
    } finally {
      setProfileBusy(false);
    }
  };

  const handleChangePassword = async (e: React.FormEvent) => {
    e.preventDefault();
    setPwErr('');
    setPwMsg('');
    setPwBusy(true);
    try {
      await api.changePassword({
        current_password: currentPassword,
        new_password: newPassword,
      });
      setCurrentPassword('');
      setNewPassword('');
      setPwMsg('Password updated and other sessions revoked.');
    } catch (err) {
      setPwErr(err instanceof Error ? err.message : 'Failed to update password');
    } finally {
      setPwBusy(false);
    }
  };

  if (!user) return null;

  return (
    <div className="max-w-2xl mx-auto space-y-6">
      <div>
        <h1 className="text-2xl font-bold">Account &amp; Appearance Settings</h1>
        <p className="text-sm text-slate-500 dark:text-slate-400">
          Manage your profile identity, color theme, and account security credentials.
        </p>
      </div>

      <form
        onSubmit={(e) => void handleSaveProfile(e)}
        className="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-6 shadow-sm space-y-4"
      >
        <h2 className="text-base font-semibold flex items-center gap-2">
          <UserIcon className="w-4 h-4 text-sky-500" />
          Profile &amp; Theme
        </h2>

        {profileMsg && (
          <div className="p-3 rounded-lg text-xs bg-emerald-50 text-emerald-800 dark:bg-emerald-950/60 dark:text-emerald-300 border border-emerald-200 dark:border-emerald-800">
            {profileMsg}
          </div>
        )}
        {profileErr && (
          <div className="p-3 rounded-lg text-xs bg-rose-50 text-rose-700 dark:bg-rose-950/60 dark:text-rose-300 border border-rose-200 dark:border-rose-800">
            {profileErr}
          </div>
        )}

        <div className="grid grid-cols-1 sm:grid-cols-2 gap-4 text-sm">
          <div>
            <label className="block text-xs font-semibold text-slate-500 mb-1">Username</label>
            <input
              type="text"
              disabled
              value={`@${user.username}`}
              className="w-full px-3 py-2 rounded-lg border border-slate-200 dark:border-slate-800 bg-slate-100 dark:bg-slate-950 opacity-75"
            />
          </div>
          <div>
            <label className="block text-xs font-semibold text-slate-500 mb-1">Email</label>
            <input
              type="text"
              disabled
              value={user.email}
              className="w-full px-3 py-2 rounded-lg border border-slate-200 dark:border-slate-800 bg-slate-100 dark:bg-slate-950 opacity-75"
            />
          </div>
        </div>

        <div>
          <label htmlFor="settings-display-name" className="block text-xs font-semibold mb-1">
            Display Name
          </label>
          <input
            id="settings-display-name"
            type="text"
            required
            value={displayName}
            onChange={(e) => setDisplayName(e.target.value)}
            className="w-full px-3 py-2 rounded-lg text-sm border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800"
          />
        </div>

        <div>
          <span className="block text-xs font-semibold mb-2">Interface Color Theme</span>
          <div className="flex gap-3">
            <button
              type="button"
              onClick={() => setTheme('dark')}
              className={`flex-1 py-2.5 px-4 rounded-lg border text-sm font-medium inline-flex items-center justify-center gap-2 ${
                theme === 'dark'
                  ? 'border-sky-500 bg-sky-50 text-sky-900 dark:bg-sky-950/50 dark:text-sky-200'
                  : 'border-slate-200 dark:border-slate-800'
              }`}
            >
              <Moon className="w-4 h-4" />
              Dark Observatory
            </button>
            <button
              type="button"
              onClick={() => setTheme('light')}
              className={`flex-1 py-2.5 px-4 rounded-lg border text-sm font-medium inline-flex items-center justify-center gap-2 ${
                theme === 'light'
                  ? 'border-sky-500 bg-sky-50 text-sky-900 dark:bg-sky-950/50 dark:text-sky-200'
                  : 'border-slate-200 dark:border-slate-800'
              }`}
            >
              <Sun className="w-4 h-4" />
              Light Daylight
            </button>
          </div>
        </div>

        <div className="flex justify-end">
          <button
            type="submit"
            disabled={profileBusy}
            className="inline-flex items-center gap-2 px-4 py-2 rounded-lg text-sm font-semibold bg-sky-600 hover:bg-sky-500 text-white disabled:opacity-50"
          >
            <Save className="w-4 h-4" />
            {profileBusy ? 'Saving...' : 'Save Preferences'}
          </button>
        </div>
      </form>

      <form
        onSubmit={(e) => void handleChangePassword(e)}
        className="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-6 shadow-sm space-y-4"
      >
        <h2 className="text-base font-semibold flex items-center gap-2">
          <KeyRound className="w-4 h-4 text-amber-500" />
          Change Password
        </h2>

        {pwMsg && (
          <div className="p-3 rounded-lg text-xs bg-emerald-50 text-emerald-800 dark:bg-emerald-950/60 dark:text-emerald-300 border border-emerald-200 dark:border-emerald-800">
            {pwMsg}
          </div>
        )}
        {pwErr && (
          <div className="p-3 rounded-lg text-xs bg-rose-50 text-rose-700 dark:bg-rose-950/60 dark:text-rose-300 border border-rose-200 dark:border-rose-800">
            {pwErr}
          </div>
        )}

        <div>
          <label htmlFor="cur-pw" className="block text-xs font-semibold mb-1">
            Current Password
          </label>
          <input
            id="cur-pw"
            type="password"
            required
            value={currentPassword}
            onChange={(e) => setCurrentPassword(e.target.value)}
            className="w-full px-3 py-2 rounded-lg text-sm border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800"
          />
        </div>

        <div>
          <label htmlFor="new-pw" className="block text-xs font-semibold mb-1">
            New Password (minimum 8 characters)
          </label>
          <input
            id="new-pw"
            type="password"
            required
            minLength={8}
            value={newPassword}
            onChange={(e) => setNewPassword(e.target.value)}
            className="w-full px-3 py-2 rounded-lg text-sm border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800"
          />
        </div>

        <div className="flex justify-end">
          <button
            type="submit"
            disabled={pwBusy}
            className="px-4 py-2 rounded-lg text-sm font-semibold bg-amber-600 hover:bg-amber-500 text-white disabled:opacity-50"
          >
            {pwBusy ? 'Updating...' : 'Update Password'}
          </button>
        </div>
      </form>
    </div>
  );
}

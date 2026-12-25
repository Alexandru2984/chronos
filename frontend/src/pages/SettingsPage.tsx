import React, { useState } from 'react';
import { FileCode, KeyRound, Moon, Save, Sun } from 'lucide-react';
import { api, ApiError } from '../api/client';
import { useAuth } from '../contexts/AuthContext';
import { useTheme } from '../contexts/ThemeContext';

export function SettingsPage() {
  const { user, refresh } = useAuth();
  const { theme, setTheme } = useTheme();

  const [displayName, setDisplayName] = useState(user?.display_name || '');
  const [profileMsg, setProfileMsg] = useState('');
  const [profileErr, setProfileErr] = useState('');

  const [currentPassword, setCurrentPassword] = useState('');
  const [newPassword, setNewPassword] = useState('');
  const [pwMsg, setPwMsg] = useState('');
  const [pwErr, setPwErr] = useState('');

  const handleSaveProfile = async (e: React.FormEvent) => {
    e.preventDefault();
    setProfileMsg('');
    setProfileErr('');
    try {
      await api.updateProfile(displayName);
      await refresh();
      setProfileMsg('Profile updated.');
    } catch (err) {
      setProfileErr(err instanceof ApiError ? err.message : 'Failed to update profile');
    }
  };

  const handlePassword = async (e: React.FormEvent) => {
    e.preventDefault();
    setPwMsg('');
    setPwErr('');
    try {
      await api.changePassword(currentPassword, newPassword);
      setCurrentPassword('');
      setNewPassword('');
      setPwMsg('Password updated and other sessions revoked.');
    } catch (err) {
      setPwErr(err instanceof ApiError ? err.message : 'Failed to update password');
    }
  };

  return (
    <div className="max-w-3xl mx-auto space-y-6">
      <div>
        <h1 className="text-2xl font-bold text-slate-900 dark:text-white">Account Settings</h1>
        <p className="text-sm text-slate-600 dark:text-slate-400">
          Manage your profile, security credentials, appearance, and API specification.
        </p>
      </div>

      <section className="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-6 space-y-4">
        <h2 className="text-base font-semibold text-slate-900 dark:text-white">Profile</h2>
        {profileMsg && <p className="text-sm text-emerald-600 dark:text-emerald-400">{profileMsg}</p>}
        {profileErr && <p className="text-sm text-rose-600 dark:text-rose-400">{profileErr}</p>}
        <form onSubmit={handleSaveProfile} className="space-y-4">
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <div>
              <span className="text-xs font-medium text-slate-500">Email</span>
              <p className="mt-1 text-sm font-mono">{user?.email}</p>
            </div>
            <div>
              <span className="text-xs font-medium text-slate-500">Username</span>
              <p className="mt-1 text-sm font-mono">{user?.username}</p>
            </div>
          </div>

          <label className="block space-y-1">
            <span className="text-sm font-medium">Display Name</span>
            <input
              type="text"
              required
              value={displayName}
              onChange={(e) => setDisplayName(e.target.value)}
              className="w-full max-w-md rounded-lg border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-3 py-2 text-sm"
            />
          </label>
          <button
            type="submit"
            className="inline-flex items-center gap-2 px-4 py-2 rounded-lg text-sm font-semibold bg-cosmos-600 hover:bg-cosmos-700 text-white"
          >
            <Save className="w-4 h-4" />
            Save Profile
          </button>
        </form>
      </section>

      <section className="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-6 space-y-4">
        <h2 className="text-base font-semibold text-slate-900 dark:text-white flex items-center gap-2">
          <KeyRound className="w-4 h-4 text-cosmos-500" />
          Change Password
        </h2>
        {pwMsg && <p className="text-sm text-emerald-600 dark:text-emerald-400">{pwMsg}</p>}
        {pwErr && <p className="text-sm text-rose-600 dark:text-rose-400">{pwErr}</p>}
        <form onSubmit={handlePassword} className="space-y-3 max-w-md">
          <label className="block space-y-1">
            <span className="text-sm font-medium">Current Password</span>
            <input
              type="password"
              required
              value={currentPassword}
              onChange={(e) => setCurrentPassword(e.target.value)}
              className="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-3 py-2 text-sm"
            />
          </label>
          <label className="block space-y-1">
            <span className="text-sm font-medium">New Password</span>
            <input
              type="password"
              required
              minLength={8}
              value={newPassword}
              onChange={(e) => setNewPassword(e.target.value)}
              className="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-3 py-2 text-sm"
            />
          </label>
          <button
            type="submit"
            className="px-4 py-2 rounded-lg text-sm font-semibold bg-slate-800 dark:bg-slate-700 hover:bg-slate-700 text-white"
          >
            Update Password
          </button>
        </form>
      </section>

      <section className="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-6 flex flex-wrap items-center justify-between gap-4">
        <div>
          <h2 className="text-base font-semibold text-slate-900 dark:text-white">Appearance &amp; API</h2>
          <p className="text-xs text-slate-500 dark:text-slate-400">
            Choose light or dark interface theme, or inspect the OpenAPI 3.1 contract.
          </p>
        </div>
        <div className="flex items-center gap-2">
          <button
            type="button"
            onClick={() => setTheme('light')}
            className={`inline-flex items-center gap-1.5 px-3 py-2 rounded-lg text-xs font-semibold border ${
              theme === 'light'
                ? 'border-cosmos-500 bg-cosmos-500/15 text-cosmos-600'
                : 'border-slate-300 dark:border-slate-700'
            }`}
          >
            <Sun className="w-4 h-4" />
            Light
          </button>
          <button
            type="button"
            onClick={() => setTheme('dark')}
            className={`inline-flex items-center gap-1.5 px-3 py-2 rounded-lg text-xs font-semibold border ${
              theme === 'dark'
                ? 'border-cosmos-500 bg-cosmos-500/15 text-cosmos-300'
                : 'border-slate-300 dark:border-slate-700'
            }`}
          >
            <Moon className="w-4 h-4" />
            Dark
          </button>
          <a
            href="/api/v1/openapi.yaml"
            target="_blank"
            rel="noreferrer"
            className="inline-flex items-center gap-1.5 px-3 py-2 rounded-lg text-xs font-semibold border border-slate-300 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800"
          >
            <FileCode className="w-4 h-4" />
            OpenAPI YAML
          </a>
        </div>
      </section>
    </div>
  );
}

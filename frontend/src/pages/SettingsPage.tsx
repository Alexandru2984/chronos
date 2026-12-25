import { useAuth } from '../context/AuthContext';

export default function SettingsPage() {
  const { user } = useAuth();
  return (
    <div className="max-w-2xl space-y-6">
      <div>
        <h1 className="text-2xl font-semibold">Settings</h1>
        <p className="text-sm text-slate-500">Manage your profile and preferences.</p>
      </div>
      <div className="card p-5">
        <h2 className="font-semibold mb-3">Profile</h2>
        <div className="text-sm space-y-2">
          <div><span className="text-slate-500">Display name:</span> {user?.display_name}</div>
          <div><span className="text-slate-500">Email:</span> {user?.email}</div>
          <div><span className="text-slate-500">User ID:</span> <span className="font-mono text-xs">{user?.id}</span></div>
        </div>
      </div>
      <div className="card p-5">
        <h2 className="font-semibold mb-3">Appearance</h2>
        <p className="text-sm text-slate-500">Use the theme toggle in the header to switch between light and dark mode. The preference is saved locally.</p>
      </div>
      <div className="card p-5">
        <h2 className="font-semibold mb-3">About Chronos</h2>
        <p className="text-sm text-slate-500">Chronos is a deterministic branching universe simulation engine. Simulations run on the backend and are persisted to PostgreSQL.</p>
      </div>
    </div>
  );
}

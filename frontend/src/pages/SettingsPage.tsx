import { useAuth } from '../lib/auth'

export default function SettingsPage() {
  const { user } = useAuth()
  return (
    <div className="space-y-6 max-w-2xl">
      <div>
        <h1 className="text-3xl font-bold">Settings</h1>
        <p className="text-gray-600 dark:text-gray-400">Account and application preferences.</p>
      </div>
      <section className="card p-5 space-y-3">
        <h2 className="font-semibold">Profile</h2>
        <div><div className="label">Display name</div><div className="input bg-gray-50 dark:bg-gray-950">{user?.displayName}</div></div>
        <div><div className="label">Email</div><div className="input bg-gray-50 dark:bg-gray-950">{user?.email}</div></div>
        <p className="text-sm text-gray-500">Profile editing and sharing controls are available via API; this page confirms the authenticated account context.</p>
      </section>
      <section className="card p-5 space-y-3">
        <h2 className="font-semibold">About</h2>
        <p className="text-sm text-gray-600 dark:text-gray-400">Chronos is a deterministic branching universe simulation engine. The backend is authoritative for simulation, persistence, and authorization.</p>
      </section>
    </div>
  )
}

import { FormEvent, useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { api, Universe } from '../lib/api'

const defaultFactions = [
  { key:'solari', name:'Solari Republic', description:'Trade-focused civilization', population:100, food:120, energy:100, materials:80, technology:20, stability:600 },
  { key:'kessari', name:'Kessari Dominion', description:'Resource-heavy industrial power', population:120, food:100, energy:120, materials:140, technology:15, stability:550 },
]

export default function DashboardPage() {
  const [universes, setUniverses] = useState<Universe[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [name, setName] = useState('')
  const [description, setDescription] = useState('')
  const [seed, setSeed] = useState(42)
  const [creating, setCreating] = useState(false)

  const load = async () => {
    setLoading(true)
    try { const r = await api.listUniverses(); setUniverses(r.universes || []) }
    catch (e: any) { setError(e.message) }
    finally { setLoading(false) }
  }
  useEffect(() => { load() }, [])

  const onCreate = async (e: FormEvent) => {
    e.preventDefault(); setCreating(true); setError('')
    try {
      await api.createUniverse({ name, description, seed: Number(seed), factions: defaultFactions })
      setName(''); setDescription('')
      await load()
    } catch (e: any) { setError(e.message) } finally { setCreating(false) }
  }

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-3xl font-bold">Universes</h1>
        <p className="text-gray-600 dark:text-gray-400">Create fictional worlds and simulate alternate timelines.</p>
      </div>

      <div className="grid md:grid-cols-2 gap-6">
        <section className="card p-5">
          <h2 className="text-lg font-semibold mb-4">Create universe</h2>
          <form onSubmit={onCreate} className="space-y-3">
            <div><label className="label">Name</label><input className="input" value={name} onChange={e=>setName(e.target.value)} required /></div>
            <div><label className="label">Description</label><textarea className="input" value={description} onChange={e=>setDescription(e.target.value)} rows={3} /></div>
            <div><label className="label">Seed</label><input className="input" type="number" value={seed} onChange={e=>setSeed(Number(e.target.value))} /></div>
            <p className="text-xs text-gray-500">A root timeline and two starter factions are created automatically. You can edit details after creation.</p>
            {error && <div className="text-sm text-red-600">{error}</div>}
            <button className="btn-primary" disabled={creating}>{creating ? 'Creating...' : 'Create universe'}</button>
          </form>
        </section>

        <section className="card p-5">
          <div className="flex items-center justify-between mb-4">
            <h2 className="text-lg font-semibold">Your universes</h2>
            <button className="btn-secondary" onClick={load}>Refresh</button>
          </div>
          {loading ? <div className="text-gray-500">Loading...</div> : universes.length === 0 ? (
            <div className="text-gray-500 py-8 text-center border border-dashed border-gray-300 dark:border-gray-700 rounded-lg">No universes yet. Create one to get started.</div>
          ) : (
            <div className="space-y-3">
              {universes.map(u => (
                <Link key={u.id} to={`/universes/${u.id}`} className="block p-4 rounded-lg border border-gray-200 dark:border-gray-800 hover:border-accent">
                  <div className="flex items-center justify-between gap-3">
                    <div>
                      <div className="font-medium">{u.name}</div>
                      <div className="text-sm text-gray-500 line-clamp-2">{u.description || 'No description'}</div>
                    </div>
                    <div className="text-xs text-gray-500 text-right">
                      <div>Seed {u.seed}</div>
                      <div>{u.isArchived ? 'Archived' : 'Active'}</div>
                    </div>
                  </div>
                </Link>
              ))}
            </div>
          )}
        </section>
      </div>
    </div>
  )
}

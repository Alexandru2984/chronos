import { FormEvent, useEffect, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { api, Faction, Timeline, Universe } from '../lib/api'

export default function UniversePage() {
  const { id = '' } = useParams()
  const nav = useNavigate()
  const [universe, setUniverse] = useState<Universe | null>(null)
  const [factions, setFactions] = useState<Faction[]>([])
  const [timelines, setTimelines] = useState<Timeline[]>([])
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(true)
  const [newTimelineName, setNewTimelineName] = useState('')

  const load = async () => {
    setLoading(true)
    try {
      const [u, t] = await Promise.all([api.getUniverse(id), api.listTimelines(id)])
      setUniverse(u.universe); setFactions(u.factions || []); setTimelines(t.timelines || [])
    } catch (e: any) { setError(e.message) } finally { setLoading(false) }
  }
  useEffect(() => { load() }, [id])

  const save = async (e: FormEvent) => {
    e.preventDefault()
    if (!universe) return
    try { await api.patchUniverse(id, { name: universe.name, description: universe.description, seed: Number(universe.seed), isArchived: universe.isArchived }); await load() }
    catch (e: any) { setError(e.message) }
  }

  const createTimeline = async () => {
    if (!newTimelineName.trim()) return
    try { const r = await api.createTimeline(id, { name: newTimelineName }); setNewTimelineName(''); await load(); nav(`/timelines/${r.timeline.id}`) }
    catch (e: any) { setError(e.message) }
  }

  const remove = async () => {
    if (!confirm('Delete this universe and all its timelines? This cannot be undone.')) return
    try { await api.deleteUniverse(id); nav('/') } catch (e: any) { setError(e.message) }
  }

  if (loading) return <div className="text-gray-500">Loading...</div>
  if (!universe) return <div className="text-red-600">Universe not found. {error}</div>

  return (
    <div className="space-y-6">
      <div className="flex items-start justify-between gap-4">
        <div>
          <h1 className="text-3xl font-bold">{universe.name}</h1>
          <p className="text-gray-600 dark:text-gray-400">Universe configuration and timelines.</p>
        </div>
        <div className="flex gap-2">
          <Link className="btn-secondary" to="/compare">Compare timelines</Link>
          <button className="btn-danger" onClick={remove}>Delete</button>
        </div>
      </div>
      {error && <div className="text-sm text-red-600">{error}</div>}

      <div className="grid lg:grid-cols-2 gap-6">
        <section className="card p-5">
          <h2 className="font-semibold text-lg mb-4">Universe settings</h2>
          <form onSubmit={save} className="space-y-3">
            <div><label className="label">Name</label><input className="input" value={universe.name} onChange={e=>setUniverse({...universe, name:e.target.value})} /></div>
            <div><label className="label">Description</label><textarea className="input" rows={3} value={universe.description} onChange={e=>setUniverse({...universe, description:e.target.value})} /></div>
            <div><label className="label">Seed</label><input className="input" type="number" value={universe.seed} onChange={e=>setUniverse({...universe, seed:Number(e.target.value)})} /></div>
            <label className="flex items-center gap-2 text-sm"><input type="checkbox" checked={universe.isArchived} onChange={e=>setUniverse({...universe, isArchived:e.target.checked})} /> Archived</label>
            <button className="btn-primary">Save changes</button>
          </form>
        </section>

        <section className="card p-5">
          <h2 className="font-semibold text-lg mb-4">Factions (initial state)</h2>
          <div className="space-y-3">
            {factions.map(f => (
              <div key={f.id} className="p-3 rounded-lg border border-gray-200 dark:border-gray-800">
                <div className="font-medium">{f.name} <span className="text-xs text-gray-500">({f.key})</span></div>
                <div className="text-xs text-gray-600 dark:text-gray-400 mt-1 grid grid-cols-3 gap-1">
                  <span>Pop: {f.population}</span><span>Food: {f.food}</span><span>Energy: {f.energy}</span>
                  <span>Mat: {f.materials}</span><span>Tech: {f.technology}</span><span>Stab: {f.stability}</span>
                </div>
              </div>
            ))}
            {factions.length === 0 && <div className="text-gray-500">No factions.</div>}
          </div>
          <p className="text-xs text-gray-500 mt-4">Faction editing is supported through the API and import/export; this view shows the configured initial state.</p>
        </section>
      </div>

      <section className="card p-5">
        <div className="flex items-center justify-between gap-4 mb-4">
          <h2 className="font-semibold text-lg">Timelines</h2>
          <div className="flex gap-2">
            <input className="input" placeholder="New timeline name" value={newTimelineName} onChange={e=>setNewTimelineName(e.target.value)} />
            <button className="btn-primary" onClick={createTimeline}>Create</button>
          </div>
        </div>
        <div className="grid md:grid-cols-2 gap-3">
          {timelines.map(t => (
            <Link key={t.id} to={`/timelines/${t.id}`} className="p-4 rounded-lg border border-gray-200 dark:border-gray-800 hover:border-accent">
              <div className="font-medium">{t.name}</div>
              <div className="text-sm text-gray-500">{t.parentTimelineId ? `Forked at tick ${t.forkTick}` : 'Root timeline'} · Tick {t.currentTick} · {t.status}</div>
            </Link>
          ))}
        </div>
      </section>
    </div>
  )
}

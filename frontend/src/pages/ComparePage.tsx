import { useEffect, useState } from 'react'
import { api, Timeline, Universe } from '../lib/api'

export default function ComparePage() {
  const [universes, setUniverses] = useState<Universe[]>([])
  const [universeId, setUniverseId] = useState('')
  const [timelines, setTimelines] = useState<Timeline[]>([])
  const [left, setLeft] = useState('')
  const [right, setRight] = useState('')
  const [tick, setTick] = useState(0)
  const [result, setResult] = useState<any>(null)
  const [error, setError] = useState('')

  useEffect(() => { (async () => {
    try { const r = await api.listUniverses(); setUniverses(r.universes || []); if (r.universes?.[0]) setUniverseId(r.universes[0].id) } catch (e:any) { setError(e.message) }
  })() }, [])

  useEffect(() => { if (!universeId) return; (async () => {
    try { const r = await api.listTimelines(universeId); setTimelines(r.timelines || []); if (r.timelines?.[0]) { setLeft(r.timelines[0].id); setRight(r.timelines[1]?.id || r.timelines[0].id); setTick(r.timelines[0].currentTick || 0) } } catch (e:any) { setError(e.message) }
  })() }, [universeId])

  const run = async () => {
    setError('')
    try { const r = await api.compare({ leftTimelineId: left, rightTimelineId: right, tick: Number(tick) }); setResult(r) } catch (e:any) { setError(e.message) }
  }

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-3xl font-bold">Compare timelines</h1>
        <p className="text-gray-600 dark:text-gray-400">Inspect how two timelines diverge at a chosen tick.</p>
      </div>
      {error && <div className="text-sm text-red-600">{error}</div>}
      <section className="card p-5 grid md:grid-cols-4 gap-3 items-end">
        <div>
          <label className="label">Universe</label>
          <select className="input" value={universeId} onChange={e=>setUniverseId(e.target.value)}>
            {universes.map(u => <option key={u.id} value={u.id}>{u.name}</option>)}
          </select>
        </div>
        <div>
          <label className="label">Left timeline</label>
          <select className="input" value={left} onChange={e=>setLeft(e.target.value)}>{timelines.map(t => <option key={t.id} value={t.id}>{t.name}</option>)}</select>
        </div>
        <div>
          <label className="label">Right timeline</label>
          <select className="input" value={right} onChange={e=>setRight(e.target.value)}>{timelines.map(t => <option key={t.id} value={t.id}>{t.name}</option>)}</select>
        </div>
        <div>
          <label className="label">Tick</label>
          <input className="input" type="number" min={0} value={tick} onChange={e=>setTick(Number(e.target.value))} />
        </div>
        <div className="md:col-span-4"><button className="btn-primary" onClick={run}>Compare</button></div>
      </section>

      {result && (
        <div className="grid lg:grid-cols-2 gap-6">
          <section className="card p-5">
            <h2 className="font-semibold mb-3">Differences (left - right)</h2>
            <div className="overflow-auto">
              <table className="w-full text-sm">
                <thead><tr className="text-left border-b border-gray-200 dark:border-gray-800"><th className="py-2">Faction</th><th>Pop</th><th>Food</th><th>Energy</th><th>Mat</th><th>Tech</th><th>Stab</th></tr></thead>
                <tbody>
                  {(result.diffs || []).map((d: any) => (
                    <tr key={d.key} className="border-b border-gray-100 dark:border-gray-900">
                      <td className="py-2 font-medium">{d.key}</td>
                      <td>{d.populationDiff}</td><td>{d.foodDiff}</td><td>{d.energyDiff}</td><td>{d.materialsDiff}</td><td>{d.technologyDiff}</td><td>{d.stabilityDiff}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </section>
          <section className="card p-5">
            <h2 className="font-semibold mb-3">Raw states</h2>
            <pre className="text-xs overflow-auto max-h-[420px] bg-gray-50 dark:bg-gray-950 p-3 rounded">{JSON.stringify({left: result.left, right: result.right}, null, 2)}</pre>
          </section>
        </div>
      )}
    </div>
  )
}

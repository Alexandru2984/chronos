import { useEffect, useMemo, useState } from 'react'
import { useParams } from 'react-router-dom'
import { api, SimEvent, Snapshot, Timeline } from '../lib/api'
import { LineChart, Line, XAxis, YAxis, Tooltip, CartesianGrid, ResponsiveContainer, Legend } from 'recharts'
import ReactFlow, { Background, Controls, MiniMap, Node, Edge } from 'reactflow'
import 'reactflow/dist/style.css'

export default function TimelinePage() {
  const { id = '' } = useParams()
  const [timeline, setTimeline] = useState<Timeline | null>(null)
  const [allTimelines, setAllTimelines] = useState<Timeline[]>([])
  const [snapshots, setSnapshots] = useState<Snapshot[]>([])
  const [events, setEvents] = useState<SimEvent[]>([])
  const [selectedTick, setSelectedTick] = useState<number>(0)
  const [snapshot, setSnapshot] = useState<Snapshot | null>(null)
  const [ticksToRun, setTicksToRun] = useState(10)
  const [jobStatus, setJobStatus] = useState('')
  const [error, setError] = useState('')
  const [forkName, setForkName] = useState('')
  const [forkTick, setForkTick] = useState(0)
  const [eventName, setEventName] = useState('')
  const [eventKey, setEventKey] = useState('')
  const [eventTick, setEventTick] = useState(1)
  const [eventFoodDelta, setEventFoodDelta] = useState(0)

  const load = async () => {
    try {
      const t = await api.getTimeline(id)
      setTimeline(t.timeline)
      const [snaps, evs, tls] = await Promise.all([api.listSnapshots(id), api.listEvents(id), api.listTimelines(t.timeline.universeId)])
      setSnapshots(snaps.snapshots || [])
      setEvents(evs.events || [])
      setAllTimelines(tls.timelines || [])
      const tick = t.timeline.currentTick
      setSelectedTick(tick)
      setForkTick(tick)
      if (snaps.snapshots?.length) {
        const last = snaps.snapshots[snaps.snapshots.length - 1]
        setSnapshot(last)
      }
    } catch (e: any) { setError(e.message) }
  }
  useEffect(() => { load() }, [id])

  const loadSnapshot = async (tick: number) => {
    try { const r = await api.getSnapshot(id, tick); setSnapshot(r.snapshot); setSelectedTick(tick) } catch (e: any) { setError(e.message) }
  }

  const runSim = async () => {
    setError(''); setJobStatus('Starting...')
    try {
      const r = await api.simulate(id, { ticks: Number(ticksToRun) })
      setJobStatus(`Job ${r.job.status}`)
      // poll
      const poll = async () => {
        const j = await api.getJob(r.job.id)
        setJobStatus(`${j.job.status} (${j.job.completedTicks}/${j.job.targetTicks})`)
        if (j.job.status === 'completed' || j.job.status === 'failed' || j.job.status === 'cancelled') {
          await load()
          return
        }
        setTimeout(poll, 1000)
      }
      setTimeout(poll, 800)
    } catch (e: any) { setError(e.message); setJobStatus('') }
  }

  const fork = async () => {
    if (!forkName.trim()) return
    try { await api.forkTimeline(id, { name: forkName, description: 'Forked from UI', forkTick: Number(forkTick) }); setForkName(''); await load() }
    catch (e: any) { setError(e.message) }
  }

  const createEvent = async () => {
    if (!eventName.trim() || !eventKey.trim()) return
    try {
      await api.createEvent(id, { key: eventKey.trim(), name: eventName.trim(), kind: 'scheduled', trigger: { tick: Number(eventTick) }, effect: { effects: [{ foodDelta: Number(eventFoodDelta) }] }, scheduledTick: Number(eventTick) })
      setEventName(''); setEventKey(''); setEventFoodDelta(0); await load()
    } catch (e: any) { setError(e.message) }
  }

  const chartData = useMemo(() => snapshots.map(s => {
    const factions = (s.state?.factions || []) as any[]
    const totalPop = factions.reduce((a, f) => a + (f.population || 0), 0)
    const totalFood = factions.reduce((a, f) => a + (f.food || 0), 0)
    const totalEnergy = factions.reduce((a, f) => a + (f.energy || 0), 0)
    const avgStability = factions.length ? factions.reduce((a,f)=>a+(f.stability||0),0)/factions.length : 0
    return { tick: s.tick, population: totalPop, food: totalFood, energy: totalEnergy, stability: Math.round(avgStability) }
  }), [snapshots])

  const graph = useMemo(() => {
    const nodes: Node[] = allTimelines.map((t, i) => ({ id: t.id, position: { x: (i % 4) * 260, y: Math.floor(i / 4) * 120 }, data: { label: `${t.name} (t=${t.currentTick})` }, style: { border: t.id===id ? '2px solid #0f766e' : '1px solid #888', padding: 8, borderRadius: 8, background: 'white', fontSize: 12 } }))
    const edges: Edge[] = allTimelines.filter(t => t.parentTimelineId).map(t => ({ id: `${t.parentTimelineId}-${t.id}`, source: t.parentTimelineId!, target: t.id, label: `fork @${t.forkTick}`, animated: false }))
    return { nodes, edges }
  }, [allTimelines, id])

  const factions = (snapshot?.state?.factions || []) as any[]

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-3xl font-bold">{timeline?.name || 'Timeline'}</h1>
        <p className="text-gray-600 dark:text-gray-400">Current tick: {timeline?.currentTick ?? 0} · Status: {timeline?.status}</p>
      </div>
      {error && <div className="text-sm text-red-600">{error}</div>}

      <div className="grid lg:grid-cols-3 gap-6">
        <section className="card p-5 space-y-3">
          <h2 className="font-semibold">Simulate</h2>
          <label className="label">Ticks to advance</label>
          <input className="input" type="number" min={1} max={1000} value={ticksToRun} onChange={e=>setTicksToRun(Number(e.target.value))} />
          <button className="btn-primary w-full" onClick={runSim}>Run simulation</button>
          {jobStatus && <div className="text-sm text-gray-600 dark:text-gray-400">Job: {jobStatus}</div>}
        </section>

        <section className="card p-5 space-y-3">
          <h2 className="font-semibold">Fork timeline</h2>
          <label className="label">New timeline name</label>
          <input className="input" value={forkName} onChange={e=>setForkName(e.target.value)} placeholder="e.g. Cooperative future" />
          <label className="label">Fork tick</label>
          <input className="input" type="number" min={0} max={timeline?.currentTick ?? 0} value={forkTick} onChange={e=>setForkTick(Number(e.target.value))} />
          <button className="btn-secondary w-full" onClick={fork}>Create branch</button>
        </section>

        <section className="card p-5 space-y-3">
          <h2 className="font-semibold">Add scheduled event</h2>
          <label className="label">Event key</label>
          <input className="input" value={eventKey} onChange={e=>setEventKey(e.target.value)} placeholder="food-aid" />
          <label className="label">Name</label>
          <input className="input" value={eventName} onChange={e=>setEventName(e.target.value)} placeholder="Food aid" />
          <div className="grid grid-cols-2 gap-2">
            <div><label className="label">Tick</label><input className="input" type="number" min={1} value={eventTick} onChange={e=>setEventTick(Number(e.target.value))} /></div>
            <div><label className="label">Food delta</label><input className="input" type="number" value={eventFoodDelta} onChange={e=>setEventFoodDelta(Number(e.target.value))} /></div>
          </div>
          <button className="btn-secondary w-full" onClick={createEvent}>Add event</button>
        </section>
      </div>

      <section className="card p-5">
        <h2 className="font-semibold mb-4">Timeline graph</h2>
        <div style={{ height: 320 }} className="border border-gray-200 dark:border-gray-800 rounded-lg overflow-hidden">
          <ReactFlow nodes={graph.nodes} edges={graph.edges} fitView>
            <MiniMap />
            <Controls />
            <Background />
          </ReactFlow>
        </div>
      </section>

      <div className="grid lg:grid-cols-2 gap-6">
        <section className="card p-5">
          <h2 className="font-semibold mb-4">Aggregate metrics</h2>
          <div style={{ height: 300 }}>
            <ResponsiveContainer width="100%" height="100%">
              <LineChart data={chartData}>
                <CartesianGrid strokeDasharray="3 3" />
                <XAxis dataKey="tick" />
                <YAxis />
                <Tooltip />
                <Legend />
                <Line type="monotone" dataKey="population" stroke="#0f766e" dot={false} />
                <Line type="monotone" dataKey="food" stroke="#b45309" dot={false} />
                <Line type="monotone" dataKey="energy" stroke="#2563eb" dot={false} />
                <Line type="monotone" dataKey="stability" stroke="#7c3aed" dot={false} />
              </LineChart>
            </ResponsiveContainer>
          </div>
        </section>

        <section className="card p-5">
          <div className="flex items-center justify-between mb-4">
            <h2 className="font-semibold">Snapshot inspector (tick {selectedTick})</h2>
            <select className="input max-w-[160px]" value={selectedTick} onChange={e=>loadSnapshot(Number(e.target.value))}>
              {snapshots.map(s => <option key={s.tick} value={s.tick}>Tick {s.tick}</option>)}
            </select>
          </div>
          {factions.length === 0 ? <div className="text-gray-500">No snapshot loaded.</div> : (
            <div className="space-y-3">
              {factions.map((f:any) => (
                <div key={f.key} className="p-3 border border-gray-200 dark:border-gray-800 rounded-lg">
                  <div className="font-medium">{f.name || f.key}</div>
                  <div className="grid grid-cols-3 gap-2 text-sm mt-1 text-gray-700 dark:text-gray-300">
                    <span>Population: {f.population}</span><span>Food: {f.food}</span><span>Energy: {f.energy}</span>
                    <span>Materials: {f.materials}</span><span>Tech: {f.technology}</span><span>Stability: {f.stability}</span>
                  </div>
                </div>
              ))}
            </div>
          )}
          {snapshot && <div className="mt-3 text-xs text-gray-500 break-all">State hash: {snapshot.stateHash}</div>}
        </section>
      </div>

      <section className="card p-5">
        <h2 className="font-semibold mb-4">Events</h2>
        {events.length === 0 ? <div className="text-gray-500">No events.</div> : (
          <div className="overflow-auto">
            <table className="w-full text-sm">
              <thead><tr className="text-left border-b border-gray-200 dark:border-gray-800"><th className="py-2">Key</th><th>Name</th><th>Kind</th><th>Status</th><th>Scheduled/Executed</th></tr></thead>
              <tbody>
                {events.map(ev => (
                  <tr key={ev.id} className="border-b border-gray-100 dark:border-gray-900">
                    <td className="py-2 font-mono text-xs">{ev.key}</td><td>{ev.name}</td><td>{ev.kind}</td><td>{ev.status}</td>
                    <td>{ev.scheduledTick ?? '-'} / {ev.executedTick ?? '-'}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>
    </div>
  )
}

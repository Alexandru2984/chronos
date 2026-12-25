import { useEffect, useMemo, useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { api } from '../api';
import type { Job, SimEvent, Snapshot, Timeline, Universe } from '../types';
import { LineChart, Line, XAxis, YAxis, Tooltip, CartesianGrid, ResponsiveContainer, Legend } from 'recharts';

export default function TimelinePage() {
  const { id = '' } = useParams();
  const [tl, setTl] = useState<Timeline | null>(null);
  const [u, setU] = useState<Universe | null>(null);
  const [snapshots, setSnapshots] = useState<Snapshot[]>([]);
  const [events, setEvents] = useState<SimEvent[]>([]);
  const [selectedTick, setSelectedTick] = useState<number>(0);
  const [selectedSnap, setSelectedSnap] = useState<Snapshot | null>(null);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [simTicks, setSimTicks] = useState(10);
  const [job, setJob] = useState<Job | null>(null);

  // fork form
  const [forkName, setForkName] = useState('');
  const [forkTick, setForkTick] = useState(0);

  // event form
  const [evName, setEvName] = useState('');
  const [evKind, setEvKind] = useState<'scheduled'|'conditional'>('scheduled');
  const [evTick, setEvTick] = useState(1);
  const [evField, setEvField] = useState('food');
  const [evOp, setEvOp] = useState('add');
  const [evAmount, setEvAmount] = useState(10);
  const [evTarget, setEvTarget] = useState('');
  const [evCondField, setEvCondField] = useState('stability');
  const [evCondOp, setEvCondOp] = useState('lt');
  const [evCondValue, setEvCondValue] = useState(100);

  const load = async () => {
    try {
      const tr = await api.getTimeline(id);
      setTl(tr.timeline);
      const [ur, sr, er] = await Promise.all([
        api.getUniverse(tr.timeline.universe_id),
        api.listSnapshots(id),
        api.listEvents(id),
      ]);
      setU(ur.universe);
      const snaps = sr.snapshots || [];
      setSnapshots(snaps);
      setEvents(er.events || []);
      const last = snaps.length ? snaps[snaps.length-1].tick : 0;
      setSelectedTick(last);
      setForkTick(last);
    } catch (e: any) { setError(e.message); }
  };
  useEffect(() => { load(); }, [id]);

  useEffect(() => {
    const s = snapshots.find(x => x.tick === selectedTick) || null;
    setSelectedSnap(s);
  }, [selectedTick, snapshots]);

  useEffect(() => {
    if (!job) return;
    if (job.status === 'completed' || job.status === 'failed' || job.status === 'canceled') return;
    const t = setInterval(async () => {
      try {
        const r = await api.getJob(job.id);
        setJob(r.job);
        if (r.job.status === 'completed' || r.job.status === 'failed' || r.job.status === 'canceled') {
          await load();
        }
      } catch {}
    }, 1000);
    return () => clearInterval(t);
  }, [job?.id, job?.status]);

  const runSim = async () => {
    setBusy(true); setError('');
    try {
      const r = await api.simulate(id, simTicks);
      setJob(r.job);
    } catch (e: any) { setError(e.message); }
    finally { setBusy(false); }
  };

  const doFork = async () => {
    setBusy(true); setError('');
    try {
      const r = await api.forkTimeline(id, { name: forkName || `Fork @ ${forkTick}`, fork_tick: forkTick, description: `Forked from ${tl?.name} at tick ${forkTick}` });
      window.location.href = `/timelines/${r.timeline.id}`;
    } catch (e: any) { setError(e.message); }
    finally { setBusy(false); }
  };

  const createEvent = async () => {
    if (!tl) return;
    setBusy(true); setError('');
    try {
      const body: any = {
        name: evName || `${evKind} event`,
        description: '',
        kind: evKind,
        priority: 0,
        one_time: true,
        effects: [{ target_faction_id: evTarget || (selectedSnap?.state.factions[0]?.id || ''), op: evOp, field: evField, amount: evAmount }]
      };
      if (evKind === 'scheduled') body.tick = evTick;
      else body.condition = { op: evCondOp, field: evCondField, target_faction_id: evTarget || (selectedSnap?.state.factions[0]?.id || ''), value: evCondValue };
      await api.createEvent(tl.id, body);
      setEvName('');
      await load();
    } catch (e: any) { setError(e.message); }
    finally { setBusy(false); }
  };

  const chartData = useMemo(() => {
    return snapshots.map(s => {
      const totalPop = s.state.factions.reduce((a,f)=>a+f.population,0);
      const totalFood = s.state.factions.reduce((a,f)=>a+f.food,0);
      const totalEnergy = s.state.factions.reduce((a,f)=>a+f.energy,0);
      const totalMaterials = s.state.factions.reduce((a,f)=>a+f.materials,0);
      return { tick: s.tick, population: totalPop, food: totalFood, energy: totalEnergy, materials: totalMaterials };
    });
  }, [snapshots]);

  const factions = selectedSnap?.state.factions || [];
  const canWrite = u?.permission === 'owner';

  if (!tl) return <div className="text-slate-500">{error || 'Loading timeline...'}</div>;

  return (
    <div className="space-y-6">
      <div>
        <div className="text-sm text-slate-500"><Link to="/" className="hover:underline">Universes</Link> / <Link to={`/universes/${tl.universe_id}`} className="hover:underline">{u?.name || 'Universe'}</Link> /</div>
        <h1 className="text-2xl font-semibold">{tl.name}</h1>
        <p className="text-sm text-slate-500">Tick {tl.current_tick} • Status {tl.status} {tl.parent_timeline_id ? `• fork of ${tl.parent_timeline_id.slice(0,8)} @ ${tl.fork_tick}` : '• root timeline'}</p>
      </div>
      {error && <div className="rounded-md bg-rose-50 text-rose-700 border border-rose-200 px-3 py-2 text-sm">{error}</div>}

      <div className="grid lg:grid-cols-3 gap-4">
        <div className="card p-5 space-y-3">
          <h2 className="font-semibold">Simulation controls</h2>
          <div><label className="label">Ticks to advance</label><input className="input" type="number" min={1} max={1000} value={simTicks} onChange={e=>setSimTicks(Number(e.target.value))} /></div>
          <button className="btn-primary w-full" onClick={runSim} disabled={busy || !canWrite}>{busy ? 'Starting...' : 'Run simulation'}</button>
          {!canWrite && <p className="text-xs text-slate-500">Read-only access.</p>}
          {job && (
            <div className="text-sm border border-slate-200 dark:border-slate-800 rounded p-3">
              <div className="font-medium">Job {job.id.slice(0,8)}</div>
              <div>Status: {job.status}</div>
              <div>Progress: {job.completed_ticks}/{job.total_ticks}</div>
              {job.error && <div className="text-rose-600">{job.error}</div>}
              {canWrite && (job.status === 'queued' || job.status === 'running') && <button className="btn-secondary mt-2" onClick={async()=>{ const r = await api.cancelJob(job.id); setJob(r.job); }}>Cancel</button>}
            </div>
          )}
        </div>

        <div className="card p-5 space-y-3">
          <h2 className="font-semibold">Fork timeline</h2>
          <div><label className="label">Fork name</label><input className="input" value={forkName} onChange={e=>setForkName(e.target.value)} placeholder={`Fork @ ${forkTick}`} /></div>
          <div><label className="label">Fork tick</label><input className="input" type="number" min={0} max={tl.current_tick} value={forkTick} onChange={e=>setForkTick(Number(e.target.value))} /></div>
          <button className="btn-secondary w-full" onClick={doFork} disabled={busy || !canWrite}>Create branch</button>
          <p className="text-xs text-slate-500">Creates an independent timeline from the selected historical tick.</p>
        </div>

        <div className="card p-5 space-y-3">
          <h2 className="font-semibold">Inspect snapshot</h2>
          <div><label className="label">Tick</label>
            <input className="input" type="range" min={0} max={tl.current_tick} value={selectedTick} onChange={e=>setSelectedTick(Number(e.target.value))} />
            <div className="text-sm text-slate-600 dark:text-slate-300 mt-1">Selected tick: {selectedTick} / {tl.current_tick}</div>
          </div>
          {selectedSnap && <div className="text-xs text-slate-500 break-all">State hash: {selectedSnap.state_hash}</div>}
        </div>
      </div>

      <div className="card p-5">
        <h2 className="font-semibold mb-3">Metrics over time</h2>
        <div style={{ width: '100%', height: 320 }}>
          <ResponsiveContainer>
            <LineChart data={chartData}>
              <CartesianGrid strokeDasharray="3 3" />
              <XAxis dataKey="tick" />
              <YAxis />
              <Tooltip />
              <Legend />
              <Line type="monotone" dataKey="population" stroke="#2563eb" dot={false} />
              <Line type="monotone" dataKey="food" stroke="#16a34a" dot={false} />
              <Line type="monotone" dataKey="energy" stroke="#f59e0b" dot={false} />
              <Line type="monotone" dataKey="materials" stroke="#9333ea" dot={false} />
            </LineChart>
          </ResponsiveContainer>
        </div>
      </div>

      <div className="grid lg:grid-cols-2 gap-4">
        <div className="card p-5">
          <h2 className="font-semibold mb-3">Faction state at tick {selectedTick}</h2>
          <div className="overflow-auto">
            <table className="w-full text-sm">
              <thead><tr className="text-left text-slate-500 border-b border-slate-200 dark:border-slate-800"><th className="py-2 pr-2">Faction</th><th className="py-2 pr-2">Pop</th><th className="py-2 pr-2">Food</th><th className="py-2 pr-2">Energy</th><th className="py-2 pr-2">Mat</th><th className="py-2 pr-2">Tech</th><th className="py-2">Stab</th></tr></thead>
              <tbody>
                {factions.map(f => (
                  <tr key={f.id} className="border-b border-slate-100 dark:border-slate-800/60">
                    <td className="py-2 pr-2 font-medium">{f.name}</td><td className="py-2 pr-2">{f.population}</td><td className="py-2 pr-2">{f.food}</td><td className="py-2 pr-2">{f.energy}</td><td className="py-2 pr-2">{f.materials}</td><td className="py-2 pr-2">{f.technology}</td><td className="py-2">{f.stability}</td>
                  </tr>
                ))}
                {factions.length===0 && <tr><td className="py-3 text-slate-500" colSpan={7}>No snapshot loaded.</td></tr>}
              </tbody>
            </table>
          </div>
        </div>

        <div className="card p-5">
          <h2 className="font-semibold mb-3">Events</h2>
          <div className="space-y-2 max-h-64 overflow-auto mb-4">
            {events.map(ev => (
              <div key={ev.id} className="border border-slate-200 dark:border-slate-800 rounded p-2 text-sm">
                <div className="font-medium">{ev.name} <span className="text-xs text-slate-500">({ev.kind}, {ev.status})</span></div>
                <div className="text-xs text-slate-500">{ev.kind==='scheduled' ? `Tick ${ev.trigger_tick}` : 'Conditional'} • priority {ev.priority}</div>
              </div>
            ))}
            {events.length===0 && <div className="text-sm text-slate-500">No events.</div>}
          </div>
          {canWrite && (
            <div className="border-t border-slate-200 dark:border-slate-800 pt-3 space-y-3">
              <h3 className="font-medium text-sm">Create event</h3>
              <div className="grid grid-cols-2 gap-2">
                <div><label className="label">Name</label><input className="input" value={evName} onChange={e=>setEvName(e.target.value)} /></div>
                <div><label className="label">Kind</label><select className="input" value={evKind} onChange={e=>setEvKind(e.target.value as any)}><option value="scheduled">scheduled</option><option value="conditional">conditional</option></select></div>
                {evKind==='scheduled' && <div><label className="label">Tick</label><input className="input" type="number" value={evTick} onChange={e=>setEvTick(Number(e.target.value))} /></div>}
                {evKind==='conditional' && <>
                  <div><label className="label">Condition field</label><select className="input" value={evCondField} onChange={e=>setEvCondField(e.target.value)}><option>stability</option><option>population</option><option>food</option><option>energy</option><option>materials</option><option>technology</option></select></div>
                  <div><label className="label">Condition op</label><select className="input" value={evCondOp} onChange={e=>setEvCondOp(e.target.value)}><option value="lt">lt</option><option value="lte">lte</option><option value="gt">gt</option><option value="gte">gte</option><option value="eq">eq</option><option value="neq">neq</option></select></div>
                  <div><label className="label">Condition value</label><input className="input" type="number" value={evCondValue} onChange={e=>setEvCondValue(Number(e.target.value))} /></div>
                </>}
                <div><label className="label">Target faction</label><select className="input" value={evTarget} onChange={e=>setEvTarget(e.target.value)}><option value="">(first faction)</option>{factions.map(f=><option key={f.id} value={f.id}>{f.name}</option>)}</select></div>
                <div><label className="label">Effect field</label><select className="input" value={evField} onChange={e=>setEvField(e.target.value)}><option>food</option><option>energy</option><option>materials</option><option>population</option><option>technology</option><option>stability</option></select></div>
                <div><label className="label">Effect op</label><select className="input" value={evOp} onChange={e=>setEvOp(e.target.value)}><option value="add">add</option><option value="sub">sub</option><option value="set">set</option></select></div>
                <div><label className="label">Amount</label><input className="input" type="number" value={evAmount} onChange={e=>setEvAmount(Number(e.target.value))} /></div>
              </div>
              <button className="btn-secondary" onClick={createEvent} disabled={busy}>Add event</button>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}

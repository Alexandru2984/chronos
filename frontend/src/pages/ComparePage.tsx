import { useEffect, useMemo, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import { api } from '../api';
import type { Timeline, Universe } from '../types';
import { BarChart, Bar, XAxis, YAxis, Tooltip, ResponsiveContainer, Legend, CartesianGrid } from 'recharts';

export default function ComparePage() {
  const [params] = useSearchParams();
  const [universes, setUniverses] = useState<Universe[]>([]);
  const [universeId, setUniverseId] = useState(params.get('universe') || '');
  const [timelines, setTimelines] = useState<Timeline[]>([]);
  const [a, setA] = useState('');
  const [b, setB] = useState('');
  const [tick, setTick] = useState<number | undefined>(undefined);
  const [result, setResult] = useState<any>(null);
  const [error, setError] = useState('');

  useEffect(() => { api.listUniverses().then(r => { setUniverses(r.universes||[]); if (!universeId && r.universes?.[0]) setUniverseId(r.universes[0].id); }).catch(e=>setError(e.message)); }, []);
  useEffect(() => {
    if (!universeId) return;
    api.listTimelines(universeId).then(r => {
      const tls = r.timelines || [];
      setTimelines(tls);
      if (tls[0]) setA(tls[0].id);
      if (tls[1]) setB(tls[1].id);
    }).catch(e=>setError(e.message));
  }, [universeId]);

  const run = async () => {
    setError('');
    try {
      const r = await api.compare({ timeline_a: a, timeline_b: b, tick });
      setResult(r);
    } catch (e:any) { setError(e.message); }
  };

  const chartData = useMemo(() => {
    if (!result) return [];
    const rows: any[] = [];
    for (const f of result.factions || []) {
      rows.push({
        name: f.name_a || f.name_b || f.faction_id,
        popA: f.metrics.population.a, popB: f.metrics.population.b,
        foodA: f.metrics.food.a, foodB: f.metrics.food.b,
      });
    }
    return rows;
  }, [result]);

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-semibold">Compare timelines</h1>
        <p className="text-sm text-slate-500">Compare two timelines side by side and inspect divergence.</p>
      </div>
      {error && <div className="rounded-md bg-rose-50 text-rose-700 border border-rose-200 px-3 py-2 text-sm">{error}</div>}
      <div className="card p-5 grid md:grid-cols-4 gap-4 items-end">
        <div><label className="label">Universe</label><select className="input" value={universeId} onChange={e=>setUniverseId(e.target.value)}>{universes.map(u=><option key={u.id} value={u.id}>{u.name}</option>)}</select></div>
        <div><label className="label">Timeline A</label><select className="input" value={a} onChange={e=>setA(e.target.value)}>{timelines.map(t=><option key={t.id} value={t.id}>{t.name} (tick {t.current_tick})</option>)}</select></div>
        <div><label className="label">Timeline B</label><select className="input" value={b} onChange={e=>setB(e.target.value)}>{timelines.map(t=><option key={t.id} value={t.id}>{t.name} (tick {t.current_tick})</option>)}</select></div>
        <div><label className="label">Tick (optional)</label><input className="input" type="number" value={tick ?? ''} onChange={e=>setTick(e.target.value===''?undefined:Number(e.target.value))} /></div>
        <div className="md:col-span-4"><button className="btn-primary" onClick={run} disabled={!a || !b}>Compare</button></div>
      </div>

      {result && (
        <>
          <div className="card p-5">
            <h2 className="font-semibold mb-2">Summary</h2>
            <div className="text-sm text-slate-600 dark:text-slate-300 space-y-1">
              <div>Tick: {result.tick}</div>
              <div>A: {result.timeline_a?.name} (current {result.timeline_a?.current_tick}) hash {result.state_a_hash?.slice(0,12)}...</div>
              <div>B: {result.timeline_b?.name} (current {result.timeline_b?.current_tick}) hash {result.state_b_hash?.slice(0,12)}...</div>
              {result.divergence?.fork_tick !== undefined && <div>Divergence: child {String(result.divergence.child).slice(0,8)} forked from parent {String(result.divergence.parent).slice(0,8)} at tick {result.divergence.fork_tick}</div>}
            </div>
          </div>

          <div className="card p-5">
            <h2 className="font-semibold mb-3">Population / Food comparison</h2>
            <div style={{width:'100%', height:320}}>
              <ResponsiveContainer>
                <BarChart data={chartData}>
                  <CartesianGrid strokeDasharray="3 3" />
                  <XAxis dataKey="name" /><YAxis /><Tooltip /><Legend />
                  <Bar dataKey="popA" name="Population A" fill="#2563eb" />
                  <Bar dataKey="popB" name="Population B" fill="#60a5fa" />
                  <Bar dataKey="foodA" name="Food A" fill="#16a34a" />
                  <Bar dataKey="foodB" name="Food B" fill="#86efac" />
                </BarChart>
              </ResponsiveContainer>
            </div>
          </div>

          <div className="card p-5 overflow-auto">
            <h2 className="font-semibold mb-3">Faction differences</h2>
            <table className="w-full text-sm">
              <thead><tr className="text-left border-b border-slate-200 dark:border-slate-800 text-slate-500"><th className="py-2 pr-2">Faction</th><th className="py-2 pr-2">Metric</th><th className="py-2 pr-2">A</th><th className="py-2 pr-2">B</th><th className="py-2 pr-2">Diff (B-A)</th><th className="py-2">% Diff</th></tr></thead>
              <tbody>
                {(result.factions || []).flatMap((f:any) => Object.entries(f.metrics).map(([k,v]: any) => (
                  <tr key={f.faction_id+k} className="border-b border-slate-100 dark:border-slate-800/60">
                    <td className="py-2 pr-2">{f.name_a || f.name_b}</td><td className="py-2 pr-2">{k}</td><td className="py-2 pr-2">{v.a}</td><td className="py-2 pr-2">{v.b}</td><td className="py-2 pr-2">{v.diff}</td><td className="py-2">{v.pct_diff === null || v.pct_diff === undefined ? 'N/A' : `${Number(v.pct_diff).toFixed(2)}%`}</td>
                  </tr>
                )))}
              </tbody>
            </table>
          </div>
        </>
      )}
    </div>
  );
}

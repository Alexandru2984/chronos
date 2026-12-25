import { useEffect, useMemo, useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { api } from '../api';
import type { Faction, Relationship, Timeline, Universe } from '../types';
import { ReactFlow, Background, Controls, MiniMap, type Node, type Edge } from '@xyflow/react';
import '@xyflow/react/dist/style.css';

function emptyFaction(n: number): Faction {
  return { id: `faction-${n}`, name: `Faction ${n}`, population: 100, food: 100, energy: 100, materials: 100, technology: 10, stability: 500, food_prod_bp:10000, food_cons_bp:10000, energy_prod_bp:10000, energy_cons_bp:10000, materials_prod_bp:10000 };
}

export default function UniversePage() {
  const { id = '' } = useParams();
  const nav = useNavigate();
  const [u, setU] = useState<Universe | null>(null);
  const [timelines, setTimelines] = useState<Timeline[]>([]);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [tab, setTab] = useState<'overview'|'factions'|'rules'|'timelines'>('overview');

  const load = async () => {
    try {
      const [ur, tr] = await Promise.all([api.getUniverse(id), api.listTimelines(id)]);
      setU(ur.universe);
      setTimelines(tr.timelines || []);
    } catch (e: any) { setError(e.message); }
  };
  useEffect(() => { load(); }, [id]);

  const saveMeta = async () => {
    if (!u) return; setBusy(true); setError('');
    try { const r = await api.patchUniverse(u.id, { name: u.name, description: u.description, seed: u.seed }); setU(r.universe); }
    catch(e:any){ setError(e.message); } finally { setBusy(false); }
  };

  const saveState = async () => {
    if (!u) return; setBusy(true); setError('');
    try { const r = await api.patchUniverse(u.id, { initial_state: u.initial_state }); setU(r.universe); }
    catch(e:any){ setError(e.message); } finally { setBusy(false); }
  };

  const saveRules = async () => {
    if (!u) return; setBusy(true); setError('');
    try { const r = await api.patchUniverse(u.id, { rules: u.rules }); setU(r.universe); }
    catch(e:any){ setError(e.message); } finally { setBusy(false); }
  };

  const addFaction = () => {
    if (!u) return;
    const n = (u.initial_state.factions?.length || 0) + 1;
    const f = emptyFaction(n);
    setU({ ...u, initial_state: { ...u.initial_state, factions: [...(u.initial_state.factions||[]), f] } });
  };
  const updateFaction = (idx: number, patch: Partial<Faction>) => {
    if (!u) return;
    const factions = [...(u.initial_state.factions||[])];
    factions[idx] = { ...factions[idx], ...patch };
    setU({ ...u, initial_state: { ...u.initial_state, factions } });
  };
  const removeFaction = (idx: number) => {
    if (!u) return;
    const factions = (u.initial_state.factions||[]).filter((_,i)=>i!==idx);
    const fid = u.initial_state.factions[idx].id;
    const relationships = (u.initial_state.relationships||[]).filter(r=>r.source_faction_id!==fid && r.target_faction_id!==fid);
    setU({ ...u, initial_state: { ...u.initial_state, factions, relationships } });
  };
  const addRelationship = () => {
    if (!u) return;
    const f = u.initial_state.factions || [];
    if (f.length < 2) return;
    const rel: Relationship = { source_faction_id: f[0].id, target_faction_id: f[1].id, score: 0 };
    setU({ ...u, initial_state: { ...u.initial_state, relationships: [...(u.initial_state.relationships||[]), rel] } });
  };
  const updateRel = (idx: number, patch: Partial<Relationship>) => {
    if (!u) return;
    const relationships = [...(u.initial_state.relationships||[])];
    relationships[idx] = { ...relationships[idx], ...patch };
    setU({ ...u, initial_state: { ...u.initial_state, relationships } });
  };
  const removeRel = (idx: number) => {
    if (!u) return;
    const relationships = (u.initial_state.relationships||[]).filter((_,i)=>i!==idx);
    setU({ ...u, initial_state: { ...u.initial_state, relationships } });
  };

  const nodes: Node[] = useMemo(() => {
    // simple tree layout by depth
    const byParent = new Map<string|null, Timeline[]>();
    for (const t of timelines) {
      const k = t.parent_timeline_id || null;
      if (!byParent.has(k)) byParent.set(k, []);
      byParent.get(k)!.push(t);
    }
    const pos = new Map<string, {x:number;y:number}>();
    const walk = (parent: string|null, depth: number, xStart: number): number => {
      const kids = (byParent.get(parent) || []).slice().sort((a,b)=>a.created_at.localeCompare(b.created_at));
      let x = xStart;
      for (const k of kids) {
        const childWidth = walk(k.id, depth+1, x);
        const width = Math.max(childWidth, 260);
        pos.set(k.id, { x: x, y: depth * 140 });
        x += width;
      }
      return Math.max(x - xStart, 260);
    };
    walk(null, 0, 0);
    return timelines.map(t => ({
      id: t.id,
      position: pos.get(t.id) || {x:0,y:0},
      data: { label: `${t.name} (tick ${t.current_tick})` },
      style: { border: '1px solid #94a3b8', borderRadius: 10, padding: 10, background: 'white', width: 240, fontSize: 12 },
    }));
  }, [timelines]);

  const edges: Edge[] = useMemo(() => timelines.filter(t=>t.parent_timeline_id).map(t => ({
    id: `${t.parent_timeline_id}-${t.id}`,
    source: t.parent_timeline_id!,
    target: t.id,
    label: `fork @ ${t.fork_tick}`,
    animated: false,
    style: { stroke: '#64748b' },
  })), [timelines]);

  if (!u) return <div className="text-slate-500">{error || 'Loading universe...'}</div>;

  const factions = u.initial_state?.factions || [];
  const relationships = u.initial_state?.relationships || [];
  const base = u.rules?.base;

  return (
    <div className="space-y-6">
      <div className="flex items-center justify-between gap-4 flex-wrap">
        <div>
          <div className="text-sm text-slate-500"><Link to="/" className="hover:underline">Universes</Link> /</div>
          <h1 className="text-2xl font-semibold">{u.name}</h1>
          <p className="text-sm text-slate-500">{u.description || 'No description.'} {u.permission !== 'owner' && <span className="ml-2 inline-block px-2 py-0.5 rounded bg-slate-200 dark:bg-slate-800 text-xs">read-only</span>}</p>
        </div>
        <div className="flex gap-2">
          <Link to={`/compare?universe=${u.id}`} className="btn-secondary">Compare timelines</Link>
        </div>
      </div>

      {error && <div className="rounded-md bg-rose-50 text-rose-700 border border-rose-200 px-3 py-2 text-sm">{error}</div>}

      <div className="flex gap-2 flex-wrap">
        {(['overview','factions','rules','timelines'] as const).map(t => (
          <button key={t} className={tab===t?'btn-primary':'btn-secondary'} onClick={()=>setTab(t)}>{t[0].toUpperCase()+t.slice(1)}</button>
        ))}
      </div>

      {tab === 'overview' && (
        <div className="card p-5 space-y-4">
          <h2 className="font-semibold">Universe settings</h2>
          <div className="grid md:grid-cols-2 gap-4">
            <div><label className="label">Name</label><input className="input" value={u.name} onChange={e=>setU({...u,name:e.target.value})} disabled={u.permission!=='owner'} /></div>
            <div><label className="label">Seed</label><input className="input" type="number" value={u.seed} onChange={e=>setU({...u,seed:Number(e.target.value)})} disabled={u.permission!=='owner'} /></div>
            <div className="md:col-span-2"><label className="label">Description</label><textarea className="input" rows={3} value={u.description} onChange={e=>setU({...u,description:e.target.value})} disabled={u.permission!=='owner'} /></div>
          </div>
          {u.permission==='owner' && <button className="btn-primary" onClick={saveMeta} disabled={busy}>{busy?'Saving...':'Save settings'}</button>}
        </div>
      )}

      {tab === 'factions' && (
        <div className="space-y-4">
          <div className="card p-5">
            <div className="flex items-center justify-between mb-4">
              <h2 className="font-semibold">Factions (initial state)</h2>
              {u.permission==='owner' && <button className="btn-secondary" onClick={addFaction}>Add faction</button>}
            </div>
            <div className="space-y-4">
              {factions.map((f, idx) => (
                <div key={idx} className="border border-slate-200 dark:border-slate-800 rounded-lg p-4">
                  <div className="flex justify-between gap-2 mb-3">
                    <div className="font-medium">{f.name || f.id}</div>
                    {u.permission==='owner' && <button className="text-sm text-rose-600" onClick={()=>removeFaction(idx)}>Remove</button>}
                  </div>
                  <div className="grid md:grid-cols-4 gap-3">
                    {([['id','ID'],['name','Name']] as const).map(([k,label])=> (
                      <div key={k}><label className="label">{label}</label><input className="input" value={(f as any)[k]} onChange={e=>updateFaction(idx,{[k]:e.target.value} as any)} disabled={u.permission!=='owner'} /></div>
                    ))}
                    {([['population','Population'],['food','Food'],['energy','Energy'],['materials','Materials'],['technology','Technology (0-1000)'],['stability','Stability (0-1000)']] as const).map(([k,label])=> (
                      <div key={k}><label className="label">{label}</label><input className="input" type="number" value={(f as any)[k]} onChange={e=>updateFaction(idx,{[k]:Number(e.target.value)} as any)} disabled={u.permission!=='owner'} /></div>
                    ))}
                  </div>
                </div>
              ))}
              {factions.length===0 && <div className="text-sm text-slate-500">No factions. Add at least one to simulate.</div>}
            </div>
          </div>
          <div className="card p-5">
            <div className="flex items-center justify-between mb-4">
              <h2 className="font-semibold">Diplomatic relationships</h2>
              {u.permission==='owner' && <button className="btn-secondary" onClick={addRelationship}>Add relationship</button>}
            </div>
            <div className="space-y-3">
              {relationships.map((r, idx) => (
                <div key={idx} className="grid md:grid-cols-4 gap-3 items-end border border-slate-200 dark:border-slate-800 rounded-lg p-3">
                  <div><label className="label">Source</label><select className="input" value={r.source_faction_id} onChange={e=>updateRel(idx,{source_faction_id:e.target.value})} disabled={u.permission!=='owner'}>{factions.map(f=><option key={f.id} value={f.id}>{f.name} ({f.id})</option>)}</select></div>
                  <div><label className="label">Target</label><select className="input" value={r.target_faction_id} onChange={e=>updateRel(idx,{target_faction_id:e.target.value})} disabled={u.permission!=='owner'}>{factions.map(f=><option key={f.id} value={f.id}>{f.name} ({f.id})</option>)}</select></div>
                  <div><label className="label">Score (-100..100)</label><input className="input" type="number" min={-100} max={100} value={r.score} onChange={e=>updateRel(idx,{score:Number(e.target.value)})} disabled={u.permission!=='owner'} /></div>
                  {u.permission==='owner' && <button className="text-sm text-rose-600" onClick={()=>removeRel(idx)}>Remove</button>}
                </div>
              ))}
              {relationships.length===0 && <div className="text-sm text-slate-500">No relationships defined.</div>}
            </div>
          </div>
          {u.permission==='owner' && <button className="btn-primary" onClick={saveState} disabled={busy}>{busy?'Saving...':'Save initial state'}</button>}
        </div>
      )}

      {tab === 'rules' && base && (
        <div className="card p-5 space-y-4">
          <h2 className="font-semibold">Simulation rules (base)</h2>
          <div className="grid md:grid-cols-3 gap-4">
            {([
              ['food_prod_per_pop','Food production per pop'],
              ['food_cons_per_pop','Food consumption per pop'],
              ['energy_prod_per_pop','Energy production per pop'],
              ['energy_cons_per_pop','Energy consumption per pop'],
              ['materials_prod_div_pop','Materials production divisor'],
              ['pop_growth_bp','Population growth (bp)'],
              ['pop_decline_bp','Population decline (bp)'],
              ['shortage_stability_pen','Shortage stability penalty'],
              ['normal_stability_recovery','Normal stability recovery'],
              ['technology_modifier_bp','Technology modifier (bp)'],
            ] as const).map(([k,label]) => (
              <div key={k}><label className="label">{label}</label><input className="input" type="number" value={(base as any)[k]} onChange={e=>setU({...u, rules: {...u.rules, base: {...u.rules.base, [k]: Number(e.target.value)}}})} disabled={u.permission!=='owner'} /></div>
            ))}
          </div>
          <div>
            <label className="label">Conditional rules (JSON array)</label>
            <textarea className="input font-mono text-xs" rows={10} value={JSON.stringify(u.rules.conditional || [], null, 2)} onChange={e=>{
              try { const v = JSON.parse(e.target.value); setU({...u, rules: {...u.rules, conditional: v}}); setError(''); } catch { /* allow editing */ }
            }} disabled={u.permission!=='owner'} />
            <p className="text-xs text-slate-500 mt-1">Advanced: declarative conditional rules with condition/overrides. Leave as [] if unused.</p>
          </div>
          {u.permission==='owner' && <button className="btn-primary" onClick={saveRules} disabled={busy}>{busy?'Saving...':'Save rules'}</button>}
        </div>
      )}

      {tab === 'timelines' && (
        <div className="space-y-4">
          <div className="card p-5">
            <div className="flex items-center justify-between mb-3">
              <h2 className="font-semibold">Timeline graph</h2>
              <div className="text-sm text-slate-500">{timelines.length} timeline(s)</div>
            </div>
            <div style={{ height: 420 }} className="border border-slate-200 dark:border-slate-800 rounded-lg overflow-hidden">
              <ReactFlow nodes={nodes} edges={edges} fitView onNodeClick={(_,n)=>nav(`/timelines/${n.id}`)}>
                <Background />
                <Controls />
                <MiniMap />
              </ReactFlow>
            </div>
          </div>
          <div className="card p-5">
            <h2 className="font-semibold mb-3">Timelines</h2>
            <div className="space-y-2">
              {timelines.map(t => (
                <div key={t.id} className="flex items-center justify-between gap-3 border border-slate-200 dark:border-slate-800 rounded-lg px-3 py-2">
                  <div>
                    <Link to={`/timelines/${t.id}`} className="font-medium hover:text-brand-600">{t.name}</Link>
                    <div className="text-xs text-slate-500">Tick {t.current_tick} • {t.status}{t.parent_timeline_id ? ` • forked from ${t.parent_timeline_id.slice(0,8)} @ ${t.fork_tick}` : ' • root'}</div>
                  </div>
                  <div className="flex gap-2">
                    <Link to={`/timelines/${t.id}`} className="btn-secondary">Open</Link>
                  </div>
                </div>
              ))}
              {timelines.length===0 && <div className="text-sm text-slate-500">No timelines found.</div>}
            </div>
          </div>
        </div>
      )}
    </div>
  );
}

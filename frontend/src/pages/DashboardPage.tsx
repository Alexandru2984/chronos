import { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { api } from '../api';
import type { Universe } from '../types';

const defaultState = {
  tick: 0,
  factions: [
    { id: 'faction-a', name: 'Faction A', population: 100, food: 100, energy: 100, materials: 100, technology: 10, stability: 500, food_prod_bp:10000, food_cons_bp:10000, energy_prod_bp:10000, energy_cons_bp:10000, materials_prod_bp:10000 }
  ],
  relationships: []
};

export default function DashboardPage() {
  const [universes, setUniverses] = useState<Universe[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [showCreate, setShowCreate] = useState(false);
  const [name, setName] = useState('');
  const [description, setDescription] = useState('');
  const [seed, setSeed] = useState(1);
  const [busy, setBusy] = useState(false);

  const load = async () => {
    setLoading(true);
    try { const r = await api.listUniverses(); setUniverses(r.universes || []); }
    catch (e: any) { setError(e.message); }
    finally { setLoading(false); }
  };
  useEffect(() => { load(); }, []);

  const create = async () => {
    setBusy(true); setError('');
    try {
      await api.createUniverse({ name, description, seed, initial_state: defaultState, rules: { base: {food_prod_per_pop:2,food_cons_per_pop:1,energy_prod_per_pop:1,energy_cons_per_pop:1,materials_prod_div_pop:10,pop_growth_bp:100,pop_decline_bp:200,shortage_stability_pen:20,normal_stability_recovery:5,technology_modifier_bp:10000}, conditional: [] } });
      setShowCreate(false); setName(''); setDescription(''); setSeed(1);
      await load();
    } catch (e: any) { setError(e.message); } finally { setBusy(false); }
  };

  const onDelete = async (id: string) => {
    if (!confirm('Delete this universe? This cannot be undone.')) return;
    await api.deleteUniverse(id); await load();
  };
  const onDuplicate = async (id: string) => { await api.duplicateUniverse(id); await load(); };
  const onArchive = async (u: Universe) => { await api.patchUniverse(u.id, { archived: !u.archived_at }); await load(); };

  const onImport = async (file: File) => {
    const text = await file.text();
    const doc = JSON.parse(text);
    await api.importUniverse(doc);
    await load();
  };

  const onExport = async (u: Universe) => {
    const doc = await api.exportUniverse(u.id);
    const blob = new Blob([JSON.stringify(doc, null, 2)], {type:'application/json'});
    const a = document.createElement('a');
    a.href = URL.createObjectURL(blob);
    a.download = `${u.name.replace(/[^a-z0-9-_]+/gi,'_').toLowerCase()}-export.json`;
    a.click();
    URL.revokeObjectURL(a.href);
  };

  return (
    <div>
      <div className="flex items-center justify-between gap-4 mb-6 flex-wrap">
        <div>
          <h1 className="text-2xl font-semibold">Universes</h1>
          <p className="text-sm text-slate-500">Create worlds, simulate timelines, compare outcomes.</p>
        </div>
        <div className="flex gap-2">
          <label className="btn-secondary cursor-pointer">
            Import JSON
            <input type="file" accept="application/json" className="hidden" onChange={e=>{ const f=e.target.files?.[0]; if(f) onImport(f).catch((err:any)=>setError(err.message)); e.target.value=''; }} />
          </label>
          <button className="btn-primary" onClick={()=>setShowCreate(v=>!v)}>{showCreate ? 'Close' : 'New universe'}</button>
        </div>
      </div>
      {error && <div className="mb-4 rounded-md bg-rose-50 text-rose-700 border border-rose-200 px-3 py-2 text-sm">{error}</div>}
      {showCreate && (
        <div className="card p-5 mb-6">
          <h2 className="font-semibold mb-3">Create universe</h2>
          <div className="grid md:grid-cols-2 gap-4">
            <div><label className="label">Name</label><input className="input" value={name} onChange={e=>setName(e.target.value)} placeholder="My universe" /></div>
            <div><label className="label">Seed</label><input className="input" type="number" value={seed} onChange={e=>setSeed(Number(e.target.value))} /></div>
            <div className="md:col-span-2"><label className="label">Description</label><textarea className="input" value={description} onChange={e=>setDescription(e.target.value)} rows={3} /></div>
          </div>
          <div className="mt-4 flex gap-2">
            <button className="btn-primary" disabled={busy || !name.trim()} onClick={create}>{busy?'Creating...':'Create universe'}</button>
            <button className="btn-secondary" onClick={()=>setShowCreate(false)}>Cancel</button>
          </div>
        </div>
      )}
      {loading ? <div className="text-slate-500">Loading universes...</div> : universes.length === 0 ? (
        <div className="card p-10 text-center text-slate-500">
          <p className="font-medium text-slate-700 dark:text-slate-200 mb-2">No universes yet</p>
          <p className="text-sm">Create your first universe to start simulating alternate histories.</p>
        </div>
      ) : (
        <div className="grid md:grid-cols-2 xl:grid-cols-3 gap-4">
          {universes.map(u => (
            <div key={u.id} className="card p-5 flex flex-col">
              <div className="flex items-start justify-between gap-2">
                <div>
                  <Link to={`/universes/${u.id}`} className="font-semibold hover:text-brand-600">{u.name}</Link>
                  <div className="text-xs text-slate-500 mt-1">Seed {u.seed} • {u.permission || 'owner'}{u.archived_at ? ' • archived' : ''}</div>
                </div>
              </div>
              <p className="text-sm text-slate-600 dark:text-slate-400 mt-3 line-clamp-3 flex-1">{u.description || 'No description.'}</p>
              <div className="mt-4 flex flex-wrap gap-2 text-xs">
                <Link to={`/universes/${u.id}`} className="btn-secondary">Open</Link>
                {u.permission === 'owner' && <button className="btn-secondary" onClick={()=>onDuplicate(u.id)}>Duplicate</button>}
                {u.permission === 'owner' && <button className="btn-secondary" onClick={()=>onArchive(u)}>{u.archived_at?'Restore':'Archive'}</button>}
                <button className="btn-secondary" onClick={()=>onExport(u)}>Export</button>
                {u.permission === 'owner' && <button className="btn-danger" onClick={()=>onDelete(u.id)}>Delete</button>}
              </div>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}

import { useCallback, useEffect, useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { api } from '../api/client';
import { FactionEditor } from '../components/FactionEditor';
import { RelationshipEditor } from '../components/RelationshipEditor';
import { RulesEditor } from '../components/RulesEditor';
import { TimelineGraph } from '../components/TimelineGraph';
import { Alert, ConfirmDialog, Field, Loading, PageHeader, Panel, Tabs } from '../components/ui';
import type { Universe } from '../types';

export function UniversePage() {
  const { id } = useParams<{ id: string }>();
  const navigate = useNavigate();
  const [universe, setUniverse] = useState<Universe | null>(null);
  const [tab, setTab] = useState('overview');
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [saving, setSaving] = useState(false);
  const [confirm, setConfirm] = useState<'delete' | null>(null);
  const [shareEmail, setShareEmail] = useState('');
  const [newTimelineName, setNewTimelineName] = useState('');

  const load = useCallback(async () => {
    if (!id) return;
    setLoading(true);
    setError('');
    try {
      const res = await api.getUniverse(id);
      setUniverse(res.universe);
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Could not load universe');
    } finally {
      setLoading(false);
    }
  }, [id]);

  useEffect(() => {
    void load();
  }, [load]);

  const owner = universe?.access === 'owner';
  const atTickZero = (universe?.timelines ?? []).some((t) => t.parent_timeline_id === null && t.current_tick === 0);

  const saveBlueprint = async () => {
    if (!universe) return;
    setSaving(true);
    setError('');
    setNotice('');
    try {
      const res = await api.replaceUniverse(universe.id, {
        name: universe.name,
        description: universe.description,
        seed: universe.seed,
        factions: universe.factions,
        relationships: universe.relationships,
        rules: universe.rules,
        events: universe.events,
      });
      setUniverse(res.universe);
      setNotice('Universe definition saved.');
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Could not save universe');
    } finally {
      setSaving(false);
    }
  };

  const patchMeta = async () => {
    if (!universe) return;
    setSaving(true);
    setError('');
    try {
      const res = await api.patchUniverse(universe.id, {
        name: universe.name,
        description: universe.description,
        seed: universe.seed,
      });
      setUniverse({ ...universe, ...res.universe });
      setNotice('Metadata updated.');
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Could not update metadata');
    } finally {
      setSaving(false);
    }
  };

  const exportDoc = async () => {
    if (!universe) return;
    try {
      const doc = await api.exportUniverse(universe.id);
      const blob = new Blob([JSON.stringify(doc, null, 2)], { type: 'application/json' });
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = `chronos-${universe.name.toLowerCase().replace(/[^a-z0-9]+/g, '-')}.json`;
      a.click();
      URL.revokeObjectURL(url);
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Export failed');
    }
  };

  if (loading) return <Loading label="Loading universe…" />;
  if (!universe) return <Alert kind="error">{error || 'Universe not found'}</Alert>;

  return (
    <div>
      <PageHeader
        title={universe.name}
        subtitle={universe.description || 'No description'}
        actions={
          <>
            <span className="ch-tag">{universe.access === 'owner' ? 'Owner' : 'Read-only share'}</span>
            <button className="ch-btn text-xs" onClick={() => void exportDoc()}>Export</button>
            {owner && (
              <>
                <button className="ch-btn text-xs" onClick={() => void api.duplicateUniverse(universe.id).then((r) => navigate(`/universes/${r.universe.id}`))}>Duplicate</button>
                <button className="ch-btn text-xs" onClick={() => void api.setArchived(universe.id, !universe.archived).then(load)}>
                  {universe.archived ? 'Restore' : 'Archive'}
                </button>
                <button className="ch-btn ch-btn-danger text-xs" onClick={() => setConfirm('delete')}>Delete</button>
              </>
            )}
          </>
        }
      />
      {error && <div className="mb-4"><Alert kind="error">{error}</Alert></div>}
      {notice && <div className="mb-4"><Alert kind="success">{notice}</Alert></div>}

      <Tabs
        active={tab}
        onChange={setTab}
        tabs={[
          { id: 'overview', label: 'Overview' },
          { id: 'factions', label: 'Factions' },
          { id: 'relationships', label: 'Relationships' },
          { id: 'rules', label: 'Rules' },
          { id: 'graph', label: 'Timeline graph' },
          ...(owner ? [{ id: 'sharing', label: 'Sharing' }] : []),
        ]}
      />

      {tab === 'overview' && (
        <div className="grid gap-5 lg:grid-cols-2">
          <Panel className="space-y-3">
            <h2 className="text-lg font-bold">Metadata</h2>
            <Field label="Name" htmlFor="meta-name">
              <input id="meta-name" className="ch-input" value={universe.name} disabled={!owner} onChange={(e) => setUniverse({ ...universe, name: e.target.value })} />
            </Field>
            <Field label="Description" htmlFor="meta-desc">
              <textarea id="meta-desc" className="ch-textarea" rows={3} value={universe.description} disabled={!owner} onChange={(e) => setUniverse({ ...universe, description: e.target.value })} />
            </Field>
            <Field label="Seed" htmlFor="meta-seed">
              <input id="meta-seed" type="number" className="ch-input w-40" value={universe.seed} disabled={!owner} onChange={(e) => setUniverse({ ...universe, seed: Math.trunc(Number(e.target.value) || 0) })} />
            </Field>
            {owner && <button className="ch-btn ch-btn-primary" onClick={() => void patchMeta()} disabled={saving}>Save metadata</button>}
            <p className="text-xs ch-mono" style={{ color: 'var(--muted)' }}>ID: {universe.id} · schema v{universe.schema_version}</p>
          </Panel>
          <Panel className="space-y-3">
            <h2 className="text-lg font-bold">Timelines ({universe.timelines.length})</h2>
            <div className="space-y-2 max-h-80 overflow-y-auto">
              {universe.timelines.map((tl) => (
                <Link
                  key={tl.id}
                  to={`/timelines/${tl.id}`}
                  className="block rounded-lg border p-3 no-underline"
                  style={{ borderColor: 'var(--border)', color: 'var(--text)' }}
                >
                  <div className="flex items-center justify-between gap-2">
                    <span className="font-semibold">{tl.name}</span>
                    <span className="ch-tag">Tick {tl.current_tick}</span>
                  </div>
                  <div className="text-xs mt-1 ch-mono" style={{ color: 'var(--muted)' }}>
                    {tl.parent_timeline_id ? `Forked at ${tl.fork_tick}` : 'Root'} · {tl.status}
                  </div>
                </Link>
              ))}
            </div>
            {owner && (
              <div className="flex gap-2 pt-2">
                <input className="ch-input" placeholder="Optional new root timeline name" value={newTimelineName} onChange={(e) => setNewTimelineName(e.target.value)} />
                <button
                  className="ch-btn ch-btn-primary shrink-0"
                  onClick={() => void api.createRootTimeline(universe.id, newTimelineName).then(() => { setNewTimelineName(''); void load(); })}
                >
                  Add root
                </button>
              </div>
            )}
          </Panel>
        </div>
      )}

      {tab === 'factions' && (
        <div className="space-y-4">
          <FactionEditor factions={universe.factions} onChange={(factions) => setUniverse({ ...universe, factions })} disabled={!owner} />
          {owner && <button className="ch-btn ch-btn-primary" onClick={() => void saveBlueprint()} disabled={saving || !atTickZero}>
            {saving ? 'Saving…' : 'Save blueprint'}
          </button>}
          {!atTickZero && owner && <Alert kind="info">Blueprint editing is available only while the root timeline remains at tick 0. Use timeline rules and events to change a running simulation.</Alert>}
        </div>
      )}

      {tab === 'relationships' && (
        <div className="space-y-4">
          <RelationshipEditor factions={universe.factions} relationships={universe.relationships} onChange={(relationships) => setUniverse({ ...universe, relationships })} disabled={!owner} />
          {owner && <button className="ch-btn ch-btn-primary" onClick={() => void saveBlueprint()} disabled={saving || !atTickZero}>Save blueprint</button>}
        </div>
      )}

      {tab === 'rules' && (
        <div className="space-y-4">
          <RulesEditor rules={universe.rules} factions={universe.factions} onChange={(rules) => setUniverse({ ...universe, rules })} disabled={!owner} />
          {owner && <button className="ch-btn ch-btn-primary" onClick={() => void saveBlueprint()} disabled={saving || !atTickZero}>Save blueprint</button>}
        </div>
      )}

      {tab === 'graph' && (
        <TimelineGraph
          timelines={universe.timelines}
          onSelect={(tlId) => navigate(`/timelines/${tlId}`)}
        />
      )}

      {tab === 'sharing' && owner && (
        <Panel className="space-y-4 max-w-2xl">
          <h2 className="text-lg font-bold">Read-only sharing</h2>
          <p className="text-sm" style={{ color: 'var(--muted)' }}>Shared users can inspect universes, timelines, snapshots and comparisons, but cannot modify or simulate.</p>
          <div className="flex gap-2">
            <input className="ch-input" placeholder="User email" value={shareEmail} onChange={(e) => setShareEmail(e.target.value)} />
            <button
              className="ch-btn ch-btn-primary shrink-0"
              onClick={() => void api.addShare(universe.id, shareEmail).then(() => { setShareEmail(''); void load(); }).catch((e) => setError(e instanceof Error ? e.message : 'Could not share'))}
              disabled={!shareEmail}
            >
              Grant read access
            </button>
          </div>
          <div className="space-y-2">
            {(universe.shares ?? []).map((s) => (
              <div key={s.user_id} className="flex items-center justify-between rounded-lg border px-3 py-2" style={{ borderColor: 'var(--border)' }}>
                <span><strong>{s.display_name}</strong> <span className="text-xs" style={{ color: 'var(--muted)' }}>({s.email})</span></span>
                <button className="ch-btn ch-btn-danger text-xs" onClick={() => void api.removeShare(universe.id, s.user_id).then(load)}>Revoke</button>
              </div>
            ))}
            {(universe.shares ?? []).length === 0 && <p className="text-sm" style={{ color: 'var(--muted)' }}>Not shared with anyone.</p>}
          </div>
        </Panel>
      )}

      <ConfirmDialog
        open={confirm === 'delete'}
        title="Delete universe"
        message={`Permanently delete "${universe.name}" and all associated timelines and snapshots?`}
        confirmLabel="Delete permanently"
        requireText={universe.name}
        onConfirm={() => void api.deleteUniverse(universe.id, universe.name).then(() => navigate('/')).catch((e) => setError(e instanceof Error ? e.message : 'Delete failed'))}
        onCancel={() => setConfirm(null)}
      />
    </div>
  );
}

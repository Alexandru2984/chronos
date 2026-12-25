import { useCallback, useEffect, useRef, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { api, ApiError } from '../api/client';
import { Alert, ConfirmDialog, EmptyState, Loading, PageHeader, Panel } from '../components/ui';
import type { ExportDocument, Universe } from '../types';

export function DashboardPage() {
  const [universes, setUniverses] = useState<Universe[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [showArchived, setShowArchived] = useState(false);
  const [confirm, setConfirm] = useState<{ kind: 'delete' | 'archive'; universe: Universe } | null>(null);
  const [importError, setImportError] = useState('');
  const fileRef = useRef<HTMLInputElement>(null);
  const navigate = useNavigate();

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const res = await api.listUniverses(showArchived);
      setUniverses(res.universes);
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Could not load universes');
    } finally {
      setLoading(false);
    }
  }, [showArchived]);

  useEffect(() => {
    void load();
  }, [load]);

  const handleConfirm = async () => {
    if (!confirm) return;
    const u = confirm.universe;
    setConfirm(null);
    try {
      if (confirm.kind === 'delete') {
        await api.deleteUniverse(u.id, u.name);
      } else {
        await api.setArchived(u.id, !u.archived);
      }
      await load();
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Action failed');
    }
  };

  const handleImport = async (file: File | undefined) => {
    if (!file) return;
    setImportError('');
    try {
      const doc = JSON.parse(await file.text()) as ExportDocument;
      const res = await api.importUniverse(doc);
      navigate(`/universes/${res.universe.id}`);
    } catch (e) {
      setImportError(e instanceof ApiError ? e.message : 'Invalid universe document');
    }
  };

  return (
    <div>
      <PageHeader
        title="Universes"
        subtitle="Deterministic worlds, laws and branching histories."
        actions={
          <>
            <label className="flex items-center gap-2 text-xs" style={{ color: 'var(--muted)' }}>
              <input type="checkbox" checked={showArchived} onChange={(e) => setShowArchived(e.target.checked)} />
              Show archived
            </label>
            <input
              ref={fileRef}
              type="file"
              accept="application/json,.json"
              className="hidden"
              onChange={(e) => void handleImport(e.target.files?.[0])}
            />
            <button className="ch-btn" onClick={() => fileRef.current?.click()}>Import</button>
            <Link to="/universes/new" className="ch-btn ch-btn-primary no-underline">+ New universe</Link>
          </>
        }
      />
      {error && <div className="mb-4"><Alert kind="error">{error}</Alert></div>}
      {importError && <div className="mb-4"><Alert kind="error">{importError}</Alert></div>}
      {loading ? (
        <Loading label="Loading universes…" />
      ) : universes.length === 0 ? (
        <EmptyState
          title="No universes yet"
          description="Create your first universe to define civilizations, rules and timelines."
          action={<Link to="/universes/new" className="ch-btn ch-btn-primary no-underline">Create universe</Link>}
        />
      ) : (
        <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
          {universes.map((u) => (
            <Panel key={u.id} className="flex flex-col justify-between gap-4">
              <div>
                <div className="flex items-start justify-between gap-2 mb-2">
                  <Link to={`/universes/${u.id}`} className="text-lg font-bold no-underline" style={{ color: 'var(--text)' }}>
                    {u.name}
                  </Link>
                  <div className="flex gap-1">
                    {u.archived && <span className="ch-tag">Archived</span>}
                    <span className="ch-tag">{u.access === 'owner' ? 'Owner' : 'Shared (read)'}</span>
                  </div>
                </div>
                <p className="text-sm line-clamp-2 mb-3" style={{ color: 'var(--muted)' }}>
                  {u.description || 'No description'}
                </p>
                <div className="flex flex-wrap gap-3 text-xs ch-mono" style={{ color: 'var(--muted)' }}>
                  <span>Seed {u.seed}</span>
                  <span>{u.faction_count ?? u.factions?.length ?? 0} factions</span>
                  <span>{u.timeline_count ?? u.timelines?.length ?? 0} timelines</span>
                </div>
              </div>
              <div className="flex flex-wrap gap-2 pt-3 border-t" style={{ borderColor: 'var(--border)' }}>
                <Link to={`/universes/${u.id}`} className="ch-btn text-xs no-underline">Open</Link>
                {u.access === 'owner' && (
                  <>
                    <button className="ch-btn text-xs" onClick={() => setConfirm({ kind: 'archive', universe: u })}>
                      {u.archived ? 'Restore' : 'Archive'}
                    </button>
                    <button className="ch-btn ch-btn-danger text-xs" onClick={() => setConfirm({ kind: 'delete', universe: u })}>
                      Delete
                    </button>
                  </>
                )}
              </div>
            </Panel>
          ))}
        </div>
      )}
      <ConfirmDialog
        open={confirm !== null}
        title={confirm?.kind === 'delete' ? 'Delete universe' : confirm?.universe.archived ? 'Restore universe' : 'Archive universe'}
        message={
          confirm?.kind === 'delete'
            ? `This permanently deletes "${confirm.universe.name}" and all its timelines, snapshots and events.`
            : `Are you sure you want to ${confirm?.universe.archived ? 'restore' : 'archive'} "${confirm?.universe.name}"?`
        }
        confirmLabel={confirm?.kind === 'delete' ? 'Delete permanently' : 'Continue'}
        requireText={confirm?.kind === 'delete' ? confirm.universe.name : undefined}
        onConfirm={() => void handleConfirm()}
        onCancel={() => setConfirm(null)}
      />
    </div>
  );
}

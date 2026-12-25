import { useCallback, useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { api, ApiError } from '../api/client';
import type { Universe } from '../api/types';
import { ConfirmDialog, EmptyState, ErrorState, Spinner, Badge } from '../components/ui';
import { useAuth } from '../context/AuthContext';

export function DashboardPage() {
  const { user } = useAuth();
  const [universes, setUniverses] = useState<Universe[] | null>(null);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(true);
  const [busyId, setBusyId] = useState('');
  const [deleteTarget, setDeleteTarget] = useState<Universe | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const res = await api.listUniverses();
      setUniverses(res.universes);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to load universes');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const runAction = async (id: string, action: () => Promise<unknown>) => {
    setBusyId(id);
    setError('');
    try {
      await action();
      await load();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Action failed');
    } finally {
      setBusyId('');
    }
  };

  return (
    <div className="flex flex-col gap-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold text-slate-900 dark:text-white">Universes</h1>
          <p className="text-sm text-slate-500 dark:text-slate-400">
            Signed in as {user?.display_name || user?.username}. Create a world, define its laws, and branch its history.
          </p>
        </div>
        <Link to="/universes/new" className="btn-primary">New universe</Link>
      </div>

      {error ? <ErrorState message={error} onRetry={() => void load()} /> : null}
      {loading ? <Spinner label="Loading universes" /> : null}
      {!loading && universes && universes.length === 0 ? (
        <EmptyState
          title="No universes yet"
          hint="Create your first universe to define factions, resources, rules and events."
          action={<Link to="/universes/new" className="btn-primary">Create universe</Link>}
        />
      ) : null}

      <div className="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-3">
        {universes?.map((u) => (
          <div key={u.id} className="card flex flex-col gap-3">
            <div className="flex items-start justify-between gap-2">
              <div className="min-w-0">
                <Link to={`/universes/${u.id}`} className="block truncate text-base font-semibold text-slate-900 hover:text-accent-600 dark:text-white dark:hover:text-accent-300">
                  {u.name}
                </Link>
                <p className="mt-0.5 line-clamp-2 text-xs text-slate-500 dark:text-slate-400">{u.description || 'No description'}</p>
              </div>
              <div className="flex shrink-0 flex-col items-end gap-1">
                <Badge tone={u.status === 'active' ? 'green' : 'amber'}>{u.status}</Badge>
                {u.access === 'read' ? <Badge tone="blue">shared read-only</Badge> : null}
              </div>
            </div>
            <div className="text-xs text-slate-500 dark:text-slate-400">
              Seed <span className="font-mono">{u.seed}</span> · updated {new Date(u.updated_at).toLocaleString()}
            </div>
            <div className="mt-auto flex flex-wrap gap-2">
              <Link to={`/universes/${u.id}`} className="btn-secondary px-3 py-1.5 text-xs">Open</Link>
              <button
                className="btn-ghost px-3 py-1.5 text-xs"
                disabled={busyId === u.id}
                onClick={() => void runAction(u.id, () => api.duplicateUniverse(u.id))}
              >
                Duplicate
              </button>
              {u.access === 'owner' ? (
                <>
                  <button
                    className="btn-ghost px-3 py-1.5 text-xs"
                    disabled={busyId === u.id}
                    onClick={() => void runAction(u.id, () => (u.status === 'active' ? api.archiveUniverse(u.id) : api.restoreUniverse(u.id)))}
                  >
                    {u.status === 'active' ? 'Archive' : 'Restore'}
                  </button>
                  <button className="btn-ghost px-3 py-1.5 text-xs text-rose-600 dark:text-rose-400" onClick={() => setDeleteTarget(u)}>
                    Delete
                  </button>
                </>
              ) : null}
            </div>
          </div>
        ))}
      </div>

      <ConfirmDialog
        open={deleteTarget !== null}
        title="Delete universe"
        message={`This permanently deletes "${deleteTarget?.name}" including all timelines, snapshots, events and jobs.`}
        requireText={deleteTarget?.name}
        confirmLabel="Delete universe"
        busy={busyId === deleteTarget?.id}
        onCancel={() => setDeleteTarget(null)}
        onConfirm={async () => {
          if (!deleteTarget) return;
          await runAction(deleteTarget.id, () => api.deleteUniverse(deleteTarget.id, deleteTarget.name));
          setDeleteTarget(null);
        }}
      />
    </div>
  );
}

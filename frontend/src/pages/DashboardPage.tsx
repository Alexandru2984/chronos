import { useCallback, useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import {
  Archive,
  ArchiveRestore,
  Copy,
  FolderPlus,
  Search,
  Sparkles,
  Trash2,
  Upload,
} from 'lucide-react';
import { api, ApiError } from '../api/client';
import type { Universe } from '../types/chronos';
import { ConfirmDialog } from '../components/ConfirmDialog';

export function DashboardPage() {
  const [universes, setUniverses] = useState<Universe[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [search, setSearch] = useState('');
  const [showArchived, setShowArchived] = useState(false);
  const [deleteTarget, setDeleteTarget] = useState<Universe | null>(null);
  const [actionBusy, setActionBusy] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const res = await api.listUniverses(showArchived);
      setUniverses(res.universes || []);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to load universes');
    } finally {
      setLoading(false);
    }
  }, [showArchived]);

  useEffect(() => {
    void load();
  }, [load]);

  const handleDuplicate = async (u: Universe) => {
    setActionBusy(true);
    try {
      await api.duplicateUniverse(u.id);
      await load();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to duplicate universe');
    } finally {
      setActionBusy(false);
    }
  };

  const handleToggleArchive = async (u: Universe) => {
    setActionBusy(true);
    try {
      await api.updateUniverse(u.id, { is_archived: !u.is_archived });
      await load();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to update archive state');
    } finally {
      setActionBusy(false);
    }
  };

  const handleConfirmDelete = async () => {
    if (!deleteTarget) return;
    setActionBusy(true);
    try {
      await api.deleteUniverse(deleteTarget.id);
      setDeleteTarget(null);
      await load();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to delete universe');
    } finally {
      setActionBusy(false);
    }
  };

  const filtered = universes.filter((u) => {
    const q = search.trim().toLowerCase();
    if (!q) return true;
    return u.name.toLowerCase().includes(q) || u.description.toLowerCase().includes(q);
  });

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-slate-900 dark:text-white">
            Universe Observatory
          </h1>
          <p className="text-sm text-slate-600 dark:text-slate-400">
            Create deterministic simulations, branch timelines, and compare diverging histories.
          </p>
        </div>

        <div className="flex items-center gap-2.5">
          <Link
            to="/import"
            className="inline-flex items-center gap-2 px-3.5 py-2 rounded-lg text-sm font-medium border border-slate-300 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800 transition"
          >
            <Upload className="w-4 h-4" />
            Import JSON
          </Link>
          <Link
            to="/universes/new"
            className="inline-flex items-center gap-2 px-4 py-2 rounded-lg text-sm font-semibold bg-cosmos-600 hover:bg-cosmos-700 text-white shadow-sm transition"
          >
            <FolderPlus className="w-4 h-4" />
            New Universe
          </Link>
        </div>
      </div>

      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="relative flex-1 min-w-[220px] max-w-md">
          <Search className="w-4 h-4 absolute left-3 top-1/2 -translate-y-1/2 text-slate-400" />
          <input
            type="search"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            placeholder="Filter universes by name or description…"
            className="w-full pl-9 pr-3 py-2 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 text-sm focus:outline-none focus:ring-2 focus:ring-cosmos-500"
          />
        </div>

        <label className="inline-flex items-center gap-2 text-sm text-slate-600 dark:text-slate-300 cursor-pointer">
          <input
            type="checkbox"
            checked={showArchived}
            onChange={(e) => setShowArchived(e.target.checked)}
            className="rounded border-slate-300 dark:border-slate-700 accent-cosmos-600"
          />
          Show archived universes
        </label>
      </div>

      {error && (
        <div
          role="alert"
          className="rounded-lg border border-rose-500/30 bg-rose-500/10 px-4 py-3 text-sm text-rose-700 dark:text-rose-300"
        >
          {error}
        </div>
      )}

      {loading ? (
        <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4">
          {[1, 2, 3].map((i) => (
            <div
              key={i}
              className="h-44 rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 animate-pulse p-5"
            />
          ))}
        </div>
      ) : filtered.length === 0 ? (
        <div className="rounded-2xl border border-dashed border-slate-300 dark:border-slate-800 bg-white/50 dark:bg-slate-900/40 p-12 text-center">
          <Sparkles className="w-10 h-10 mx-auto text-cosmos-500 mb-3" />
          <h2 className="text-lg font-semibold text-slate-900 dark:text-white">No universes yet</h2>
          <p className="mt-1 text-sm text-slate-600 dark:text-slate-400 max-w-md mx-auto">
            Launch the Universe Creation Wizard to define civilizations, diplomatic scores, and simulation laws.
          </p>
          <div className="mt-5 flex justify-center gap-3">
            <Link
              to="/universes/new"
              className="inline-flex items-center gap-2 px-4 py-2 rounded-lg text-sm font-semibold bg-cosmos-600 hover:bg-cosmos-700 text-white"
            >
              <FolderPlus className="w-4 h-4" />
              Create Your First Universe
            </Link>
          </div>
        </div>
      ) : (
        <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4">
          {filtered.map((u) => {
            const isOwner = u.access_role !== 'read';
            return (
              <div
                key={u.id}
                className="flex flex-col justify-between rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 shadow-sm hover:border-cosmos-500/60 transition"
              >
                <div>
                  <div className="flex items-start justify-between gap-2">
                    <Link
                      to={`/universes/${u.id}`}
                      className="text-base font-bold text-slate-900 dark:text-white hover:text-cosmos-500 transition line-clamp-1"
                    >
                      {u.name}
                    </Link>
                    <div className="flex items-center gap-1 shrink-0">
                      {!isOwner && (
                        <span className="px-2 py-0.5 rounded-full text-[11px] font-medium bg-sky-500/15 text-sky-600 dark:text-sky-300">
                          Read-only
                        </span>
                      )}
                      {u.is_archived && (
                        <span className="px-2 py-0.5 rounded-full text-[11px] font-medium bg-amber-500/15 text-amber-600 dark:text-amber-300">
                          Archived
                        </span>
                      )}
                    </div>
                  </div>
                  <p className="mt-1.5 text-sm text-slate-600 dark:text-slate-400 line-clamp-2 min-h-[2.5rem]">
                    {u.description || 'No description provided.'}
                  </p>
                  <div className="mt-3 flex flex-wrap gap-3 text-xs text-slate-500 dark:text-slate-400 font-mono">
                    <span>Seed: {u.seed}</span>
                    <span>Schema v{u.schema_version}</span>
                  </div>
                </div>

                <div className="mt-5 pt-3 border-t border-slate-100 dark:border-slate-800 flex items-center justify-between gap-2">
                  <Link
                    to={`/universes/${u.id}`}
                    className="px-3 py-1.5 rounded-lg text-xs font-semibold bg-cosmos-500/15 text-cosmos-600 dark:text-cosmos-300 hover:bg-cosmos-500/25 transition"
                  >
                    Open Workspace
                  </Link>

                  <div className="flex items-center gap-1">
                    <button
                      type="button"
                      disabled={actionBusy}
                      title="Duplicate universe"
                      aria-label={`Duplicate ${u.name}`}
                      onClick={() => handleDuplicate(u)}
                      className="p-1.5 rounded-lg text-slate-500 hover:bg-slate-100 dark:hover:bg-slate-800 hover:text-slate-900 dark:hover:text-white"
                    >
                      <Copy className="w-4 h-4" />
                    </button>
                    {isOwner && (
                      <>
                        <button
                          type="button"
                          disabled={actionBusy}
                          title={u.is_archived ? 'Restore universe' : 'Archive universe'}
                          aria-label={u.is_archived ? `Restore ${u.name}` : `Archive ${u.name}`}
                          onClick={() => handleToggleArchive(u)}
                          className="p-1.5 rounded-lg text-slate-500 hover:bg-slate-100 dark:hover:bg-slate-800 hover:text-amber-500"
                        >
                          {u.is_archived ? <ArchiveRestore className="w-4 h-4" /> : <Archive className="w-4 h-4" />}
                        </button>
                        <button
                          type="button"
                          disabled={actionBusy}
                          title="Delete universe"
                          aria-label={`Delete ${u.name}`}
                          onClick={() => setDeleteTarget(u)}
                          className="p-1.5 rounded-lg text-slate-500 hover:bg-rose-500/10 hover:text-rose-500"
                        >
                          <Trash2 className="w-4 h-4" />
                        </button>
                      </>
                    )}
                  </div>
                </div>
              </div>
            );
          })}
        </div>
      )}

      <ConfirmDialog
        open={Boolean(deleteTarget)}
        title="Delete Universe?"
        message={`Permanently delete "${deleteTarget?.name}" along with all timelines, snapshots, rules, and event histories? This cannot be undone.`}
        confirmLabel="Delete Universe"
        busy={actionBusy}
        onConfirm={handleConfirmDelete}
        onCancel={() => setDeleteTarget(null)}
      />
    </div>
  );
}

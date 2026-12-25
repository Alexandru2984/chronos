import { useCallback, useEffect, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { Archive, Copy, GitBranch, Globe2, Plus, RotateCcw, Search, Trash2, Upload } from 'lucide-react';
import { api, APIClientError } from '../api/client';
import type { Universe } from '../types/chronos';
import { Badge, Button, Card, ConfirmDialog, ErrorBanner, LoadingState } from '../components/ui';

export function DashboardPage() {
  const navigate = useNavigate();
  const [universes, setUniverses] = useState<Universe[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [search, setSearch] = useState('');
  const [showArchived, setShowArchived] = useState(false);
  const [deleteTarget, setDeleteTarget] = useState<Universe | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const res = await api.listUniverses(showArchived);
      setUniverses(res.universes || []);
    } catch (err) {
      setError(err instanceof APIClientError ? err.message : 'Failed to load universes');
    } finally {
      setLoading(false);
    }
  }, [showArchived]);

  useEffect(() => {
    void load();
  }, [load]);

  const handleDuplicate = async (u: Universe) => {
    try {
      const res = await api.duplicateUniverse(u.id, `${u.name} (Copy)`);
      navigate(`/universes/${res.universe.id}`);
    } catch (err) {
      setError(err instanceof APIClientError ? err.message : 'Failed to duplicate universe');
    }
  };

  const handleToggleArchive = async (u: Universe) => {
    try {
      await api.updateUniverse(u.id, { archived: !u.archived });
      await load();
    } catch (err) {
      setError(err instanceof APIClientError ? err.message : 'Failed to update archive status');
    }
  };

  const handleConfirmDelete = async () => {
    if (!deleteTarget) return;
    try {
      await api.deleteUniverse(deleteTarget.id);
      setDeleteTarget(null);
      await load();
    } catch (err) {
      setError(err instanceof APIClientError ? err.message : 'Failed to delete universe');
      setDeleteTarget(null);
    }
  };

  const filtered = universes.filter(
    (u) =>
      u.name.toLowerCase().includes(search.toLowerCase()) ||
      u.description.toLowerCase().includes(search.toLowerCase()),
  );

  return (
    <div className="space-y-6">
      <div className="flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h1 className="text-2xl font-bold tracking-tight">Universe Dashboard</h1>
          <p className="text-sm text-slate-600 dark:text-slate-400">
            Create fictional worlds, branch timelines, and compare historical outcomes.
          </p>
        </div>
        <div className="flex flex-wrap gap-2">
          <Link to="/import">
            <Button variant="secondary">
              <Upload className="h-4 w-4" /> Import JSON
            </Button>
          </Link>
          <Link to="/universes/new">
            <Button>
              <Plus className="h-4 w-4" /> New Universe
            </Button>
          </Link>
        </div>
      </div>

      <ErrorBanner message={error} onDismiss={() => setError('')} />

      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div className="relative flex-1 max-w-md">
          <Search className="absolute left-3 top-2.5 h-4 w-4 text-slate-400" />
          <input
            type="search"
            aria-label="Search universes"
            placeholder="Search universes..."
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            className="w-full rounded-lg border border-slate-300 bg-white pl-9 pr-3 py-2 text-sm dark:border-slate-700 dark:bg-slate-900"
          />
        </div>
        <label className="inline-flex items-center gap-2 text-sm text-slate-600 dark:text-slate-300 cursor-pointer">
          <input
            type="checkbox"
            checked={showArchived}
            onChange={(e) => setShowArchived(e.target.checked)}
            className="rounded border-slate-300"
          />
          Show archived universes
        </label>
      </div>

      {loading ? (
        <LoadingState label="Loading universes..." />
      ) : filtered.length === 0 ? (
        <Card className="p-10 text-center space-y-3">
          <Globe2 className="mx-auto h-10 w-10 text-cyan-500 opacity-80" />
          <h2 className="text-lg font-semibold">No universes found</h2>
          <p className="text-sm text-slate-500 dark:text-slate-400 max-w-md mx-auto">
            Start by creating a new universe with civilizations, laws, and a simulation seed, or import an exported universe JSON file.
          </p>
          <div className="pt-2">
            <Link to="/universes/new">
              <Button>
                <Plus className="h-4 w-4" /> Create Your First Universe
              </Button>
            </Link>
          </div>
        </Card>
      ) : (
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {filtered.map((u) => (
            <Card key={u.id} className="flex flex-col justify-between p-5 space-y-4">
              <div className="space-y-2">
                <div className="flex items-start justify-between gap-2">
                  <Link
                    to={`/universes/${u.id}`}
                    className="text-lg font-semibold hover:text-cyan-600 dark:hover:text-cyan-400 line-clamp-1"
                  >
                    {u.name}
                  </Link>
                  <div className="flex items-center gap-1 shrink-0">
                    <Badge tone={u.access_role === 'owner' ? 'cyan' : 'amber'}>
                      {u.access_role === 'owner' ? 'Owner' : 'Read-only'}
                    </Badge>
                    {u.archived && <Badge tone="slate">Archived</Badge>}
                  </div>
                </div>
                <p className="text-sm text-slate-600 dark:text-slate-400 line-clamp-2 min-h-[2.5rem]">
                  {u.description || 'No description provided.'}
                </p>
                <div className="flex flex-wrap items-center gap-3 pt-1 text-xs text-slate-500 dark:text-slate-400 font-mono">
                  <span className="inline-flex items-center gap-1">
                    <GitBranch className="h-3.5 w-3.5" /> {u.timeline_count} timelines
                  </span>
                  <span>Seed: {u.seed}</span>
                </div>
              </div>

              <div className="flex items-center justify-between gap-2 border-t border-slate-200 pt-3 dark:border-slate-800">
                <Link to={`/universes/${u.id}`}>
                  <Button size="sm">Open Workspace</Button>
                </Link>
                {u.access_role === 'owner' && (
                  <div className="flex items-center gap-1">
                    <button
                      type="button"
                      title="Duplicate universe"
                      aria-label={`Duplicate ${u.name}`}
                      onClick={() => void handleDuplicate(u)}
                      className="rounded-lg p-1.5 text-slate-500 hover:bg-slate-100 dark:text-slate-400 dark:hover:bg-slate-800"
                    >
                      <Copy className="h-4 w-4" />
                    </button>
                    <button
                      type="button"
                      title={u.archived ? 'Restore universe' : 'Archive universe'}
                      aria-label={u.archived ? `Restore ${u.name}` : `Archive ${u.name}`}
                      onClick={() => void handleToggleArchive(u)}
                      className="rounded-lg p-1.5 text-slate-500 hover:bg-slate-100 dark:text-slate-400 dark:hover:bg-slate-800"
                    >
                      {u.archived ? <RotateCcw className="h-4 w-4" /> : <Archive className="h-4 w-4" />}
                    </button>
                    <button
                      type="button"
                      title="Delete universe"
                      aria-label={`Delete ${u.name}`}
                      onClick={() => setDeleteTarget(u)}
                      className="rounded-lg p-1.5 text-rose-500 hover:bg-rose-500/10"
                    >
                      <Trash2 className="h-4 w-4" />
                    </button>
                  </div>
                )}
              </div>
            </Card>
          ))}
        </div>
      )}

      <ConfirmDialog
        open={Boolean(deleteTarget)}
        title="Delete Universe"
        message={`Are you sure you want to permanently delete "${deleteTarget?.name}" and all its timelines, snapshots, and events? This action cannot be undone.`}
        confirmLabel="Delete Universe"
        onConfirm={() => void handleConfirmDelete()}
        onCancel={() => setDeleteTarget(null)}
      />
    </div>
  );
}

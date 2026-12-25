import { useCallback, useEffect, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { api, errorMessage } from '../api/client';
import type { Universe } from '../api/types';
import { useToast } from '../components/Toast';
import {
  Badge,
  Button,
  Card,
  Checkbox,
  ConfirmDialog,
  EmptyState,
  ErrorState,
  InlineError,
  LoadingState,
  Modal,
  PageHeader,
  Textarea,
} from '../components/ui';
import { formatDate, formatNumber } from '../lib/format';

export function DashboardPage() {
  const navigate = useNavigate();
  const { notify } = useToast();
  const [universes, setUniverses] = useState<Universe[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [includeArchived, setIncludeArchived] = useState(false);
  const [deleteTarget, setDeleteTarget] = useState<Universe | null>(null);
  const [busyId, setBusyId] = useState<string | null>(null);
  const [importOpen, setImportOpen] = useState(false);
  const [importText, setImportText] = useState('');
  const [importError, setImportError] = useState<string | null>(null);
  const [importing, setImporting] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const data = await api.universes.list(includeArchived);
      setUniverses(data);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setLoading(false);
    }
  }, [includeArchived]);

  useEffect(() => {
    void load();
  }, [load]);

  const handleArchiveToggle = async (u: Universe) => {
    setBusyId(u.id);
    try {
      await api.universes.patch(u.id, { archived: !u.archived_at });
      notify(u.archived_at ? `Restored "${u.name}"` : `Archived "${u.name}"`, 'success');
      await load();
    } catch (err) {
      notify(errorMessage(err), 'error');
    } finally {
      setBusyId(null);
    }
  };

  const handleDuplicate = async (u: Universe) => {
    setBusyId(u.id);
    try {
      const copy = await api.universes.duplicate(u.id);
      notify(`Duplicated as "${copy.name}"`, 'success');
      await load();
    } catch (err) {
      notify(errorMessage(err), 'error');
    } finally {
      setBusyId(null);
    }
  };

  const confirmDelete = async () => {
    if (!deleteTarget) return;
    setBusyId(deleteTarget.id);
    try {
      await api.universes.delete(deleteTarget.id);
      notify(`Deleted "${deleteTarget.name}"`, 'success');
      setDeleteTarget(null);
      await load();
    } catch (err) {
      notify(errorMessage(err), 'error');
    } finally {
      setBusyId(null);
    }
  };

  const handleImportFile = async (file: File) => {
    setImportError(null);
    try {
      setImportText(await file.text());
    } catch {
      setImportError('Could not read file.');
    }
  };

  const submitImport = async () => {
    setImportError(null);
    let parsed: unknown;
    try {
      parsed = JSON.parse(importText);
    } catch {
      setImportError('Invalid JSON document.');
      return;
    }
    setImporting(true);
    try {
      const u = await api.universes.import(parsed);
      notify(`Imported "${u.name}"`, 'success');
      setImportOpen(false);
      setImportText('');
      navigate(`/universes/${u.id}`);
    } catch (err) {
      setImportError(errorMessage(err));
    } finally {
      setImporting(false);
    }
  };

  return (
    <div>
      <PageHeader
        eyebrow="Dashboard"
        title="Your universes"
        description="Design worlds, define their laws, and explore branching alternative histories."
        actions={
          <>
            <Button variant="outline" onClick={() => setImportOpen(true)}>
              Import universe
            </Button>
            <Link to="/universes/new">
              <Button>New universe</Button>
            </Link>
          </>
        }
      />

      <div className="mb-4 flex items-center justify-between">
        <Checkbox
          label="Show archived universes"
          checked={includeArchived}
          onChange={(e) => setIncludeArchived(e.target.checked)}
        />
        {!loading && !error && (
          <span className="text-xs text-slate-500 dark:text-slate-400">
            {universes.length} universe{universes.length === 1 ? '' : 's'}
          </span>
        )}
      </div>

      {loading && <LoadingState label="Loading universes…" />}
      {!loading && error && <ErrorState message={error} onRetry={() => void load()} />}
      {!loading && !error && universes.length === 0 && (
        <EmptyState
          title="No universes yet"
          description="Create your first universe with factions, resources, rules, and a deterministic seed, then simulate its history."
          action={
            <Link to="/universes/new" className="mt-2">
              <Button>Create your first universe</Button>
            </Link>
          }
        />
      )}
      {!loading && !error && universes.length > 0 && (
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {universes.map((u) => (
            <Card key={u.id} className="flex flex-col justify-between transition hover:shadow-md">
              <div>
                <div className="flex items-start justify-between gap-2">
                  <Link
                    to={`/universes/${u.id}`}
                    className="truncate text-base font-semibold text-slate-900 hover:text-brand-600 dark:text-white dark:hover:text-brand-400"
                  >
                    {u.name}
                  </Link>
                  {u.archived_at && <Badge tone="warning">Archived</Badge>}
                </div>
                <p className="mt-1 line-clamp-2 min-h-[2.5rem] text-sm text-slate-500 dark:text-slate-400">
                  {u.description || 'No description.'}
                </p>
                <dl className="mt-4 grid grid-cols-2 gap-2 text-xs">
                  <div>
                    <dt className="text-slate-400">Seed</dt>
                    <dd className="font-mono text-slate-700 dark:text-slate-200">{formatNumber(u.seed)}</dd>
                  </div>
                  <div>
                    <dt className="text-slate-400">Schema</dt>
                    <dd className="text-slate-700 dark:text-slate-200">v{u.schema_version}</dd>
                  </div>
                  <div>
                    <dt className="text-slate-400">Updated</dt>
                    <dd className="text-slate-700 dark:text-slate-200">{formatDate(u.updated_at)}</dd>
                  </div>
                  <div>
                    <dt className="text-slate-400">Created</dt>
                    <dd className="text-slate-700 dark:text-slate-200">{formatDate(u.created_at)}</dd>
                  </div>
                </dl>
              </div>
              <div className="mt-4 flex flex-wrap gap-1.5 border-t pt-3">
                <Link to={`/universes/${u.id}`}>
                  <Button size="sm" variant="primary">
                    Open
                  </Button>
                </Link>
                <Button size="sm" variant="outline" onClick={() => void handleDuplicate(u)} loading={busyId === u.id}>
                  Duplicate
                </Button>
                <Button size="sm" variant="outline" onClick={() => void handleArchiveToggle(u)} disabled={busyId === u.id}>
                  {u.archived_at ? 'Restore' : 'Archive'}
                </Button>
                <Button size="sm" variant="ghost" className="text-rose-600 dark:text-rose-400" onClick={() => setDeleteTarget(u)}>
                  Delete
                </Button>
              </div>
            </Card>
          ))}
        </div>
      )}

      <ConfirmDialog
        open={deleteTarget !== null}
        title="Delete universe?"
        message={
          deleteTarget
            ? `This permanently deletes "${deleteTarget.name}" with all factions, timelines, snapshots, events, and jobs. This cannot be undone.`
            : ''
        }
        confirmLabel="Delete universe"
        loading={deleteTarget !== null && busyId === deleteTarget.id}
        onConfirm={() => void confirmDelete()}
        onCancel={() => setDeleteTarget(null)}
      />

      <Modal
        open={importOpen}
        title="Import universe"
        description="Paste a Chronos export document or load a .json file."
        onClose={() => setImportOpen(false)}
        size="lg"
        footer={
          <>
            <Button variant="outline" onClick={() => setImportOpen(false)} disabled={importing}>
              Cancel
            </Button>
            <Button onClick={() => void submitImport()} loading={importing} disabled={!importText.trim()}>
              Import
            </Button>
          </>
        }
      >
        <div className="space-y-3">
          <InlineError message={importError} />
          <input
            type="file"
            accept="application/json,.json"
            aria-label="Load export file"
            onChange={(e) => {
              const file = e.target.files?.[0];
              if (file) void handleImportFile(file);
            }}
            className="block w-full text-sm text-slate-600 file:mr-3 file:rounded-lg file:border-0 file:bg-slate-100 file:px-3 file:py-2 file:text-sm file:font-medium file:text-slate-700 hover:file:bg-slate-200 dark:text-slate-300 dark:file:bg-slate-800 dark:file:text-slate-200"
          />
          <Textarea
            label="Export JSON"
            value={importText}
            onChange={(e) => setImportText(e.target.value)}
            placeholder='{"format":"chronos.universe","schema_version":1,...}'
            className="min-h-[240px] font-mono text-xs"
          />
        </div>
      </Modal>
    </div>
  );
}

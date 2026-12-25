import React, { useCallback, useEffect, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import {
  Archive,
  ArchiveRestore,
  Copy,
  FileUp,
  GitBranch,
  Globe,
  Plus,
  Search,
  Share2,
  Trash2,
  Users,
} from 'lucide-react';
import { api } from '../api/client';
import { ConfirmDialog } from '../components/ConfirmDialog';
import type { Universe } from '../types/models';

export function DashboardPage() {
  const navigate = useNavigate();
  const [universes, setUniverses] = useState<Universe[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [search, setSearch] = useState('');
  const [filterTab, setFilterTab] = useState<'active' | 'archived' | 'shared'>('active');

  const [deleteTarget, setDeleteTarget] = useState<Universe | null>(null);
  const [deleteBusy, setDeleteBusy] = useState(false);

  const [importOpen, setImportOpen] = useState(false);
  const [importJson, setImportJson] = useState('');
  const [importBusy, setImportBusy] = useState(false);
  const [importError, setImportError] = useState('');

  const loadUniverses = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const list = await api.listUniverses(true);
      setUniverses(list);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load universes');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadUniverses();
  }, [loadUniverses]);

  const handleDuplicate = async (u: Universe) => {
    try {
      const res = await api.duplicateUniverse(u.id, `${u.name} (Copy)`);
      navigate(`/universes/${res.universe.id}`);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to duplicate universe');
    }
  };

  const handleToggleArchive = async (u: Universe) => {
    try {
      await api.updateUniverse(u.id, { is_archived: !u.is_archived });
      await loadUniverses();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to update archive state');
    }
  };

  const handleConfirmDelete = async () => {
    if (!deleteTarget) return;
    setDeleteBusy(true);
    try {
      await api.deleteUniverse(deleteTarget.id);
      setDeleteTarget(null);
      await loadUniverses();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to delete universe');
    } finally {
      setDeleteBusy(false);
    }
  };

  const handleImportFile = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;
    const txt = await file.text();
    setImportJson(txt);
  };

  const handleImportSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setImportError('');
    let parsed: unknown;
    try {
      parsed = JSON.parse(importJson);
    } catch {
      setImportError('Invalid JSON syntax.');
      return;
    }
    setImportBusy(true);
    try {
      const imported = await api.importUniverse(parsed);
      setImportOpen(false);
      setImportJson('');
      navigate(`/universes/${imported.id}`);
    } catch (err) {
      setImportError(err instanceof Error ? err.message : 'Import validation failed');
    } finally {
      setImportBusy(false);
    }
  };

  const filtered = universes.filter((u) => {
    if (filterTab === 'shared' && u.access_role !== 'viewer') return false;
    if (filterTab === 'active' && (u.is_archived || u.access_role === 'viewer')) return false;
    if (filterTab === 'archived' && (!u.is_archived || u.access_role === 'viewer')) return false;
    if (search.trim()) {
      const q = search.toLowerCase();
      return u.name.toLowerCase().includes(q) || u.description.toLowerCase().includes(q);
    }
    return true;
  });

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold tracking-tight">Universes Observatory</h1>
          <p className="text-sm text-slate-500 dark:text-slate-400">
            Create deterministic worlds, simulate historical trajectories, and compare branching timelines.
          </p>
        </div>

        <div className="flex items-center gap-2.5">
          <button
            type="button"
            onClick={() => {
              setImportError('');
              setImportOpen(true);
            }}
            data-testid="open-import-btn"
            className="inline-flex items-center gap-2 px-3.5 py-2 rounded-lg text-sm font-medium border border-slate-300 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800"
          >
            <FileUp className="w-4 h-4" />
            Import JSON
          </button>
          <Link
            to="/universes/new"
            data-testid="new-universe-wizard-link"
            className="inline-flex items-center gap-2 px-4 py-2 rounded-lg text-sm font-semibold bg-sky-600 hover:bg-sky-500 text-white shadow-sm"
          >
            <Plus className="w-4 h-4" />
            New Universe
          </Link>
        </div>
      </div>

      {/* Filter & Search Bar */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="inline-flex rounded-lg p-1 bg-slate-200/70 dark:bg-slate-900 border border-slate-200 dark:border-slate-800">
          {(
            [
              ['active', 'Active Universes'],
              ['archived', 'Archived'],
              ['shared', 'Shared With Me'],
            ] as const
          ).map(([key, label]) => (
            <button
              key={key}
              type="button"
              onClick={() => setFilterTab(key)}
              className={`px-3 py-1.5 rounded-md text-xs font-semibold transition-colors ${
                filterTab === key
                  ? 'bg-white dark:bg-slate-800 text-slate-900 dark:text-white shadow-sm'
                  : 'text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-white'
              }`}
            >
              {label}
            </button>
          ))}
        </div>

        <div className="relative w-full sm:w-64">
          <Search className="w-4 h-4 text-slate-400 absolute left-3 top-2.5" />
          <input
            type="search"
            placeholder="Filter universes..."
            aria-label="Filter universes"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            className="w-full pl-9 pr-3 py-1.5 rounded-lg text-sm border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900"
          />
        </div>
      </div>

      {error && (
        <div className="p-3 rounded-lg text-sm bg-rose-50 text-rose-700 dark:bg-rose-950/60 dark:text-rose-300 border border-rose-200 dark:border-rose-800">
          {error}
        </div>
      )}

      {loading ? (
        <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4">
          {[1, 2, 3].map((i) => (
            <div
              key={i}
              className="h-44 rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 animate-pulse"
            />
          ))}
        </div>
      ) : filtered.length === 0 ? (
        <div className="rounded-2xl border border-dashed border-slate-300 dark:border-slate-800 bg-white/60 dark:bg-slate-900/40 p-12 text-center space-y-3">
          <Globe className="w-10 h-10 text-sky-500 mx-auto" />
          <h2 className="text-lg font-semibold">No Universes Found</h2>
          <p className="text-sm text-slate-500 dark:text-slate-400 max-w-md mx-auto">
            {filterTab === 'active'
              ? 'Launch the Universe Creation Wizard to define civilizations, simulation laws, and deterministic seeds.'
              : 'No universes match the selected filter.'}
          </p>
          {filterTab === 'active' && (
            <div className="pt-2">
              <Link
                to="/universes/new"
                className="inline-flex items-center gap-2 px-4 py-2 rounded-lg text-sm font-semibold bg-sky-600 hover:bg-sky-500 text-white"
              >
                <Plus className="w-4 h-4" />
                Create Your First Universe
              </Link>
            </div>
          )}
        </div>
      ) : (
        <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4">
          {filtered.map((u) => {
            const isOwner = u.access_role !== 'viewer';
            return (
              <div
                key={u.id}
                data-testid={`universe-card-${u.id}`}
                className="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 shadow-sm flex flex-col justify-between hover:border-sky-500/60 transition-colors"
              >
                <div className="space-y-2">
                  <div className="flex items-start justify-between gap-2">
                    <Link
                      to={`/universes/${u.id}`}
                      className="text-base font-bold text-slate-900 dark:text-white hover:text-sky-600 dark:hover:text-sky-400"
                    >
                      {u.name}
                    </Link>
                    <div className="flex items-center gap-1 shrink-0">
                      {!isOwner && (
                        <span className="inline-flex items-center gap-1 text-[11px] px-2 py-0.5 rounded-full bg-indigo-100 text-indigo-800 dark:bg-indigo-950 dark:text-indigo-300 font-medium">
                          <Share2 className="w-3 h-3" />
                          Read-only
                        </span>
                      )}
                      {u.is_archived && (
                        <span className="text-[11px] px-2 py-0.5 rounded-full bg-amber-100 text-amber-800 dark:bg-amber-950 dark:text-amber-300 font-medium">
                          Archived
                        </span>
                      )}
                    </div>
                  </div>

                  <p className="text-xs text-slate-600 dark:text-slate-400 line-clamp-2 min-h-[2rem]">
                    {u.description || 'Deterministic universe simulation workspace.'}
                  </p>

                  <div className="flex flex-wrap items-center gap-3 pt-1 text-xs text-slate-500 dark:text-slate-400">
                    <span className="inline-flex items-center gap-1">
                      <Users className="w-3.5 h-3.5 text-sky-500" />
                      {u.initial_config.factions.length} Factions
                    </span>
                    <span className="inline-flex items-center gap-1">
                      <GitBranch className="w-3.5 h-3.5 text-indigo-500" />
                      {u.timeline_count} Timelines
                    </span>
                    <span className="font-mono text-[11px]">Seed: {u.seed}</span>
                  </div>
                </div>

                <div className="mt-4 pt-3 border-t border-slate-100 dark:border-slate-800 flex items-center justify-between">
                  <Link
                    to={`/universes/${u.id}`}
                    className="text-xs font-semibold text-sky-600 dark:text-sky-400 hover:underline"
                  >
                    Open Observatory &rarr;
                  </Link>

                  <div className="flex items-center gap-1">
                    <button
                      type="button"
                      title="Duplicate Universe"
                      aria-label={`Duplicate ${u.name}`}
                      onClick={() => void handleDuplicate(u)}
                      className="p-1.5 rounded-lg text-slate-500 hover:text-slate-900 dark:hover:text-white hover:bg-slate-100 dark:hover:bg-slate-800"
                    >
                      <Copy className="w-4 h-4" />
                    </button>
                    {isOwner && (
                      <>
                        <button
                          type="button"
                          title={u.is_archived ? 'Restore Universe' : 'Archive Universe'}
                          aria-label={u.is_archived ? `Restore ${u.name}` : `Archive ${u.name}`}
                          onClick={() => void handleToggleArchive(u)}
                          className="p-1.5 rounded-lg text-slate-500 hover:text-slate-900 dark:hover:text-white hover:bg-slate-100 dark:hover:bg-slate-800"
                        >
                          {u.is_archived ? <ArchiveRestore className="w-4 h-4" /> : <Archive className="w-4 h-4" />}
                        </button>
                        <button
                          type="button"
                          title="Delete Universe"
                          aria-label={`Delete ${u.name}`}
                          onClick={() => setDeleteTarget(u)}
                          className="p-1.5 rounded-lg text-rose-500 hover:bg-rose-50 dark:hover:bg-rose-950/40"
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

      {/* Import Universe Modal */}
      {importOpen && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center p-4 bg-slate-950/70 backdrop-blur-sm"
          role="dialog"
          aria-modal="true"
          aria-labelledby="import-modal-title"
        >
          <div className="w-full max-w-xl rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-6 shadow-2xl space-y-4">
            <h2 id="import-modal-title" className="text-lg font-bold">
              Import Versioned Chronos Universe JSON
            </h2>
            <p className="text-xs text-slate-500 dark:text-slate-400">
              Validates schema version, faction bounds, declarative rules, acyclic timeline lineage, and SHA-256
              snapshot hashes transactionally before persisting.
            </p>

            {importError && (
              <div className="p-3 rounded-lg text-xs bg-rose-50 text-rose-700 dark:bg-rose-950/60 dark:text-rose-300 border border-rose-200 dark:border-rose-800">
                {importError}
              </div>
            )}

            <form onSubmit={(e) => void handleImportSubmit(e)} className="space-y-4">
              <div>
                <label className="block text-xs font-semibold mb-1">Upload JSON Archive File</label>
                <input
                  type="file"
                  accept=".json,application/json"
                  onChange={(e) => void handleImportFile(e)}
                  className="text-xs"
                />
              </div>

              <div>
                <label className="block text-xs font-semibold mb-1">Or Paste Export JSON Payload</label>
                <textarea
                  rows={8}
                  required
                  aria-label="Import JSON payload"
                  placeholder='{"format":"chronos.universe.export","schema_version":1,...}'
                  value={importJson}
                  onChange={(e) => setImportJson(e.target.value)}
                  className="w-full p-3 rounded-lg text-xs font-mono border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
                />
              </div>

              <div className="flex justify-end gap-2">
                <button
                  type="button"
                  disabled={importBusy}
                  onClick={() => setImportOpen(false)}
                  className="px-4 py-2 rounded-lg text-sm font-medium border border-slate-300 dark:border-slate-700"
                >
                  Cancel
                </button>
                <button
                  type="submit"
                  disabled={importBusy}
                  data-testid="submit-import-btn"
                  className="px-4 py-2 rounded-lg text-sm font-semibold bg-sky-600 hover:bg-sky-500 text-white disabled:opacity-50"
                >
                  {importBusy ? 'Validating & Importing...' : 'Validate & Import'}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}

      <ConfirmDialog
        open={Boolean(deleteTarget)}
        title="Delete Universe Permanently?"
        description={`This will permanently delete "${deleteTarget?.name ?? ''}", including all timelines, historical snapshots, and event execution records.`}
        confirmLabel="Delete Universe"
        busy={deleteBusy}
        onCancel={() => setDeleteTarget(null)}
        onConfirm={() => void handleConfirmDelete()}
      />
    </div>
  );
}

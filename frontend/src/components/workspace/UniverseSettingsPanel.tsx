import React, { useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { Copy, Download, Link2, Save, Share2, Trash2 } from 'lucide-react';
import { api, ApiError } from '../../api/client';
import type { Universe, UniverseShare } from '../../types/chronos';
import { ConfirmDialog } from '../ConfirmDialog';

interface UniverseSettingsPanelProps {
  universe: Universe;
  readOnly: boolean;
  onUpdated: () => Promise<void>;
}

export function UniverseSettingsPanel({ universe, readOnly, onUpdated }: UniverseSettingsPanelProps) {
  const navigate = useNavigate();
  const [name, setName] = useState(universe.name);
  const [description, setDescription] = useState(universe.description);
  const [seed, setSeed] = useState(universe.seed);

  const [shares, setShares] = useState<UniverseShare[]>([]);
  const [shareTarget, setShareTarget] = useState('');
  const [shareLabel, setShareLabel] = useState('');
  const [generatedLink, setGeneratedLink] = useState('');

  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [busy, setBusy] = useState(false);
  const [deleteOpen, setDeleteOpen] = useState(false);

  const loadShares = async () => {
    if (readOnly) return;
    try {
      const res = await api.listShares(universe.id);
      setShares(res.shares || []);
    } catch {
      setShares([]);
    }
  };

  useEffect(() => {
    setName(universe.name);
    setDescription(universe.description);
    setSeed(universe.seed);
    void loadShares();
  }, [universe.id, universe.name, universe.description, universe.seed, readOnly]);

  const handleSaveMeta = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    setNotice('');
    setBusy(true);
    try {
      await api.updateUniverse(universe.id, { name: name.trim(), description: description.trim(), seed });
      await onUpdated();
      setNotice('Universe settings saved.');
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to update universe');
    } finally {
      setBusy(false);
    }
  };

  const handleExport = async () => {
    setError('');
    try {
      const doc = await api.exportUniverse(universe.id);
      const blob = new Blob([JSON.stringify(doc, null, 2)], { type: 'application/json' });
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = `chronos-${universe.name.toLowerCase().replace(/[^a-z0-9]+/g, '-')}.json`;
      a.click();
      URL.revokeObjectURL(url);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Export failed');
    }
  };

  const handleCreateUserShare = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!shareTarget.trim()) return;
    setError('');
    setBusy(true);
    try {
      await api.createShare(universe.id, { target_identifier: shareTarget.trim(), label: shareLabel.trim() });
      setShareTarget('');
      setShareLabel('');
      await loadShares();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Unable to share universe');
    } finally {
      setBusy(false);
    }
  };

  const handleCreateLinkShare = async () => {
    setError('');
    setBusy(true);
    try {
      const res = await api.createShare(universe.id, { label: shareLabel.trim() || 'Public read-only link' });
      if (res.share.share_token) {
        setGeneratedLink(`${window.location.origin}/shared/${res.share.share_token}`);
      }
      setShareLabel('');
      await loadShares();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Unable to create share link');
    } finally {
      setBusy(false);
    }
  };

  const handleRevoke = async (shareId: string) => {
    try {
      await api.revokeShare(universe.id, shareId);
      await loadShares();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to revoke share');
    }
  };

  const handleDuplicate = async () => {
    setBusy(true);
    try {
      const res = await api.duplicateUniverse(universe.id);
      navigate(`/universes/${res.universe.id}`);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Duplicate failed');
    } finally {
      setBusy(false);
    }
  };

  const handleDelete = async () => {
    setBusy(true);
    try {
      await api.deleteUniverse(universe.id);
      navigate('/');
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Delete failed');
      setDeleteOpen(false);
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="space-y-6">
      {error && (
        <div role="alert" className="rounded-lg border border-rose-500/30 bg-rose-500/10 px-4 py-3 text-sm text-rose-700 dark:text-rose-300">
          {error}
        </div>
      )}
      {notice && (
        <div className="rounded-lg border border-emerald-500/30 bg-emerald-500/10 px-4 py-3 text-sm text-emerald-700 dark:text-emerald-300">
          {notice}
        </div>
      )}

      <form
        onSubmit={handleSaveMeta}
        className="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 space-y-4"
      >
        <h3 className="text-base font-semibold">Universe Metadata &amp; Seed</h3>
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
          <label className="block space-y-1">
            <span className="text-xs font-medium">Name</span>
            <input
              type="text"
              disabled={readOnly}
              required
              value={name}
              onChange={(e) => setName(e.target.value)}
              className="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-3 py-2 text-sm disabled:opacity-60"
            />
          </label>
          <label className="block space-y-1">
            <span className="text-xs font-medium">Simulation Seed</span>
            <input
              type="number"
              disabled={readOnly}
              value={seed}
              onChange={(e) => setSeed(parseInt(e.target.value, 10) || 0)}
              className="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-3 py-2 text-sm font-mono disabled:opacity-60"
            />
          </label>
        </div>
        <label className="block space-y-1">
          <span className="text-xs font-medium">Description</span>
          <textarea
            rows={3}
            disabled={readOnly}
            value={description}
            onChange={(e) => setDescription(e.target.value)}
            className="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-3 py-2 text-sm disabled:opacity-60"
          />
        </label>
        <div className="flex flex-wrap items-center gap-3">
          {!readOnly && (
            <button
              type="submit"
              disabled={busy}
              className="inline-flex items-center gap-1.5 px-4 py-2 rounded-lg text-xs font-semibold bg-cosmos-600 hover:bg-cosmos-700 text-white"
            >
              <Save className="w-3.5 h-3.5" />
              Save Changes
            </button>
          )}
          <button
            type="button"
            onClick={handleExport}
            className="inline-flex items-center gap-1.5 px-4 py-2 rounded-lg text-xs font-semibold border border-slate-300 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800"
          >
            <Download className="w-3.5 h-3.5" />
            Export Full Universe JSON
          </button>
          <button
            type="button"
            disabled={busy}
            onClick={handleDuplicate}
            className="inline-flex items-center gap-1.5 px-4 py-2 rounded-lg text-xs font-semibold border border-slate-300 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800"
          >
            <Copy className="w-3.5 h-3.5" />
            Duplicate Universe
          </button>
        </div>
      </form>

      {!readOnly && (
        <section className="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 space-y-4">
          <h3 className="text-base font-semibold flex items-center gap-2">
            <Share2 className="w-4 h-4 text-cosmos-500" />
            Read-Only Sharing
          </h3>

          <form onSubmit={handleCreateUserShare} className="flex flex-wrap items-end gap-3">
            <label className="flex-1 min-w-[200px] space-y-1">
              <span className="text-xs font-medium">Share with User (Email or Username)</span>
              <input
                type="text"
                value={shareTarget}
                onChange={(e) => setShareTarget(e.target.value)}
                placeholder="colleague@chronos.test"
                className="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-3 py-2 text-sm"
              />
            </label>
            <label className="w-48 space-y-1">
              <span className="text-xs font-medium">Label</span>
              <input
                type="text"
                value={shareLabel}
                onChange={(e) => setShareLabel(e.target.value)}
                placeholder="Optional note"
                className="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-3 py-2 text-sm"
              />
            </label>
            <button
              type="submit"
              disabled={busy || !shareTarget.trim()}
              className="px-4 py-2 rounded-lg text-xs font-semibold bg-cosmos-600 hover:bg-cosmos-700 text-white disabled:opacity-50"
            >
              Grant Read Access
            </button>
            <button
              type="button"
              disabled={busy}
              onClick={handleCreateLinkShare}
              className="inline-flex items-center gap-1.5 px-4 py-2 rounded-lg text-xs font-semibold border border-cosmos-500/50 text-cosmos-600 dark:text-cosmos-300 hover:bg-cosmos-500/10"
            >
              <Link2 className="w-3.5 h-3.5" />
              Generate Share Link
            </button>
          </form>

          {generatedLink && (
            <div className="rounded-lg border border-emerald-500/30 bg-emerald-500/10 p-3 text-xs space-y-1">
              <p className="font-semibold text-emerald-700 dark:text-emerald-300">
                Read-only share link created (copy now — token hash only is stored):
              </p>
              <code className="block break-all font-mono text-slate-900 dark:text-white">{generatedLink}</code>
            </div>
          )}

          {shares.length > 0 && (
            <div className="space-y-2 pt-2">
              {shares.map((sh) => (
                <div
                  key={sh.id}
                  className="flex items-center justify-between rounded-lg border border-slate-200 dark:border-slate-800 px-3 py-2 text-xs"
                >
                  <div>
                    <span className="font-semibold">
                      {sh.shared_with_email || sh.label || 'Capability Link'}
                    </span>
                    <span className="ml-2 text-slate-500">({sh.permission})</span>
                  </div>
                  <button
                    type="button"
                    onClick={() => handleRevoke(sh.id)}
                    className="text-rose-500 hover:underline font-medium"
                  >
                    Revoke
                  </button>
                </div>
              ))}
            </div>
          )}
        </section>
      )}

      {!readOnly && (
        <section className="rounded-xl border border-rose-500/30 bg-rose-500/5 p-5 flex flex-wrap items-center justify-between gap-4">
          <div>
            <h3 className="text-sm font-bold text-rose-700 dark:text-rose-400">Danger Zone</h3>
            <p className="text-xs text-slate-600 dark:text-slate-400">
              Permanently delete this universe and all associated timelines, snapshots, and events.
            </p>
          </div>
          <button
            type="button"
            onClick={() => setDeleteOpen(true)}
            className="inline-flex items-center gap-1.5 px-4 py-2 rounded-lg text-xs font-semibold bg-rose-600 hover:bg-rose-700 text-white"
          >
            <Trash2 className="w-3.5 h-3.5" />
            Delete Universe
          </button>
        </section>
      )}

      <ConfirmDialog
        open={deleteOpen}
        title="Delete Universe?"
        message={`Permanently delete "${universe.name}"? All timelines, snapshots, rules, and events will be destroyed.`}
        confirmLabel="Delete Forever"
        busy={busy}
        onConfirm={handleDelete}
        onCancel={() => setDeleteOpen(false)}
      />
    </div>
  );
}

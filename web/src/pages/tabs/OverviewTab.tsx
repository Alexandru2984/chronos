import { useState } from 'react';
import { api, ApiError } from '../../api/client';
import type { Universe } from '../../api/types';
import { ErrorState } from '../../components/ui';

export function downloadJson(filename: string, data: unknown): void {
  const blob = new Blob([JSON.stringify(data, null, 2)], { type: 'application/json' });
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = filename;
  a.click();
  URL.revokeObjectURL(url);
}

export function OverviewTab({
  universe,
  readOnly,
  onChanged,
}: {
  universe: Universe;
  readOnly: boolean;
  onChanged: (u: Universe) => void;
}) {
  const [name, setName] = useState(universe.name);
  const [description, setDescription] = useState(universe.description);
  const [seed, setSeed] = useState(universe.seed);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [busy, setBusy] = useState(false);

  const save = async () => {
    setBusy(true);
    setError('');
    setNotice('');
    try {
      const res = await api.patchUniverse(universe.id, { name: name.trim(), description, seed });
      onChanged(res.universe);
      setNotice('Saved.');
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Save failed');
    } finally {
      setBusy(false);
    }
  };

  const exportDoc = async () => {
    setError('');
    try {
      const doc = await api.exportUniverse(universe.id);
      downloadJson(`${universe.name.replace(/[^a-z0-9_-]+/gi, '_')}.chronos.json`, doc);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Export failed');
    }
  };

  const duplicate = async () => {
    setError('');
    try {
      await api.duplicateUniverse(universe.id);
      setNotice('Duplicated from the dashboard.');
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Duplicate failed');
    }
  };

  return (
    <div className="flex max-w-2xl flex-col gap-4">
      <div className="card flex flex-col gap-3">
        <h2 className="text-base font-semibold text-slate-900 dark:text-white">Universe metadata</h2>
        <div>
          <label className="label" htmlFor="ov-name">Name</label>
          <input id="ov-name" className="input" value={name} disabled={readOnly} onChange={(e) => setName(e.target.value)} maxLength={200} />
        </div>
        <div>
          <label className="label" htmlFor="ov-desc">Description</label>
          <textarea id="ov-desc" className="input min-h-[100px]" value={description} disabled={readOnly} onChange={(e) => setDescription(e.target.value)} maxLength={5000} />
        </div>
        <div>
          <label className="label" htmlFor="ov-seed">Simulation seed</label>
          <input
            id="ov-seed"
            type="number"
            className="input font-mono"
            value={seed}
            disabled={readOnly}
            onChange={(e) => setSeed(Number.isFinite(Number(e.target.value)) ? Number(e.target.value) : 0)}
          />
          <p className="mt-1 text-xs text-slate-500 dark:text-slate-400">New timelines inherit this seed. Existing timelines keep their own snapshots.</p>
        </div>
        {error ? <ErrorState message={error} /> : null}
        {notice ? <p className="text-sm text-emerald-600 dark:text-emerald-400">{notice}</p> : null}
        {!readOnly ? (
          <div className="flex justify-end">
            <button className="btn-primary" onClick={() => void save()} disabled={busy || !name.trim()}>
              {busy ? 'Saving…' : 'Save changes'}
            </button>
          </div>
        ) : null}
      </div>

      <div className="card flex flex-col gap-3">
        <h2 className="text-base font-semibold text-slate-900 dark:text-white">Data</h2>
        <dl className="grid grid-cols-2 gap-2 text-sm sm:grid-cols-4">
          <div><dt className="label">Identifier</dt><dd className="font-mono text-xs">{universe.id.slice(0, 8)}</dd></div>
          <div><dt className="label">Schema</dt><dd>{universe.schema_version}</dd></div>
          <div><dt className="label">Status</dt><dd>{universe.status}</dd></div>
          <div><dt className="label">Access</dt><dd>{universe.access ?? 'owner'}</dd></div>
        </dl>
        <div className="flex flex-wrap gap-2">
          <button className="btn-secondary" onClick={() => void exportDoc()}>Export JSON</button>
          <button className="btn-secondary" onClick={() => void duplicate()}>Duplicate universe</button>
        </div>
      </div>
    </div>
  );
}

import React, { useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { FileUp, Upload } from 'lucide-react';
import { api, ApiError } from '../api/client';

export function ImportExportPage() {
  const navigate = useNavigate();
  const [rawJson, setRawJson] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  const handleFile = (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;
    const reader = new FileReader();
    reader.onload = () => {
      setRawJson(typeof reader.result === 'string' ? reader.result : '');
      setError('');
    };
    reader.readAsText(file);
  };

  const handleImport = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    let parsed: unknown;
    try {
      parsed = JSON.parse(rawJson);
    } catch {
      setError('Invalid JSON syntax. Please provide a valid Chronos export JSON document.');
      return;
    }

    setBusy(true);
    try {
      const res = await api.importUniverse(parsed);
      navigate(`/universes/${res.universe.id}`);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Import failed validation');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="max-w-3xl mx-auto space-y-6">
      <div>
        <h1 className="text-2xl font-bold text-slate-900 dark:text-white">
          Import Universe Document
        </h1>
        <p className="text-sm text-slate-600 dark:text-slate-400">
          Upload or paste a versioned Chronos JSON export. All timelines, snapshots, canonical SHA-256 hashes, rules, and events are validated before transactional persistence.
        </p>
      </div>

      {error && (
        <div
          role="alert"
          className="rounded-lg border border-rose-500/30 bg-rose-500/10 px-4 py-3 text-sm text-rose-700 dark:text-rose-300"
        >
          {error}
        </div>
      )}

      <form
        onSubmit={handleImport}
        className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-6 space-y-4"
      >
        <label className="flex flex-col items-center justify-center rounded-xl border-2 border-dashed border-slate-300 dark:border-slate-700 p-6 cursor-pointer hover:border-cosmos-500 transition">
          <FileUp className="w-8 h-8 text-cosmos-500 mb-2" />
          <span className="text-sm font-medium text-slate-700 dark:text-slate-200">
            Select a Chronos .json export file
          </span>
          <input type="file" accept=".json,application/json" onChange={handleFile} className="hidden" />
        </label>

        <label className="block space-y-1.5">
          <span className="text-sm font-medium text-slate-700 dark:text-slate-200">
            Export JSON Payload
          </span>
          <textarea
            rows={14}
            required
            value={rawJson}
            onChange={(e) => setRawJson(e.target.value)}
            placeholder='{"format_version": 1, "universe": {...}, "factions": [...], "timelines": [...]}'
            className="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 p-3 font-mono text-xs focus:outline-none focus:ring-2 focus:ring-cosmos-500"
          />
        </label>

        <div className="flex justify-end">
          <button
            type="submit"
            disabled={busy || !rawJson.trim()}
            className="inline-flex items-center gap-2 px-5 py-2.5 rounded-lg text-sm font-semibold bg-cosmos-600 hover:bg-cosmos-700 text-white disabled:opacity-50"
          >
            <Upload className="w-4 h-4" />
            {busy ? 'Validating & Importing…' : 'Validate & Import Universe'}
          </button>
        </div>
      </form>
    </div>
  );
}

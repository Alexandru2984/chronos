import React, { useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { Upload } from 'lucide-react';
import { api, APIClientError } from '../api/client';
import { Button, Card, ErrorBanner } from '../components/ui';

export function ImportPage() {
  const navigate = useNavigate();
  const [rawJson, setRawJson] = useState('');
  const [error, setError] = useState('');
  const [submitting, setSubmitting] = useState(false);

  const handleFile = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;
    const text = await file.text();
    setRawJson(text);
  };

  const handleImport = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    let parsed: unknown;
    try {
      parsed = JSON.parse(rawJson);
    } catch {
      setError('Invalid JSON syntax');
      return;
    }
    setSubmitting(true);
    try {
      const res = await api.importUniverse(parsed);
      navigate(`/universes/${res.universe.id}`);
    } catch (err) {
      setError(err instanceof APIClientError ? err.message : 'Import failed');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="max-w-3xl mx-auto space-y-6">
      <div>
        <h1 className="text-2xl font-bold tracking-tight">Import Universe</h1>
        <p className="text-sm text-slate-600 dark:text-slate-400">
          Upload or paste a versioned Chronos export JSON document. All timelines, snapshots, rules, and events are validated transactionally.
        </p>
      </div>

      <ErrorBanner message={error} onDismiss={() => setError('')} />

      <Card className="p-6">
        <form onSubmit={handleImport} className="space-y-4">
          <div className="space-y-1">
            <label htmlFor="import-file" className="block text-xs font-medium">
              Choose JSON file
            </label>
            <input
              id="import-file"
              type="file"
              accept=".json,application/json"
              onChange={(e) => void handleFile(e)}
              className="block w-full text-sm text-slate-600 dark:text-slate-300 file:mr-4 file:rounded-lg file:border-0 file:bg-cyan-600 file:px-3 file:py-1.5 file:text-xs file:font-semibold file:text-white hover:file:bg-cyan-500"
            />
          </div>

          <div className="space-y-1">
            <label htmlFor="import-json-text" className="block text-xs font-medium">
              Universe Export JSON
            </label>
            <textarea
              id="import-json-text"
              rows={12}
              required
              value={rawJson}
              onChange={(e) => setRawJson(e.target.value)}
              placeholder='{"schema_version": 1, "universe": ...}'
              className="w-full rounded-lg border border-slate-300 bg-white p-3 font-mono text-xs dark:border-slate-700 dark:bg-slate-950"
            />
          </div>

          <div className="flex justify-end">
            <Button type="submit" disabled={submitting || !rawJson.trim()}>
              <Upload className="h-4 w-4" /> {submitting ? 'Validating & Importing...' : 'Import Universe'}
            </Button>
          </div>
        </form>
      </Card>
    </div>
  );
}

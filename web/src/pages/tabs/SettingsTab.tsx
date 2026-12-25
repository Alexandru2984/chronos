import { useCallback, useEffect, useRef, useState } from 'react';
import { api, ApiError } from '../../api/client';
import type { ExportDocument, Universe } from '../../api/types';
import { ConfirmDialog, ErrorState } from '../../components/ui';

interface ShareRow {
  user_id: string;
  email: string;
  username: string;
  permission: string;
}

export function SettingsTab({
  universe,
  readOnly,
  onChanged,
}: {
  universe: Universe;
  readOnly: boolean;
  onChanged: (u: Universe) => void;
}) {
  const [shares, setShares] = useState<ShareRow[]>([]);
  const [email, setEmail] = useState('');
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [busy, setBusy] = useState(false);
  const [deleteOpen, setDeleteOpen] = useState(false);
  const fileRef = useRef<HTMLInputElement>(null);

  const loadShares = useCallback(async () => {
    try {
      const res = await api.listShares(universe.id);
      setShares(res.shares);
    } catch {
      /* non-fatal */
    }
  }, [universe.id]);

  useEffect(() => {
    void loadShares();
  }, [loadShares]);

  const act = async (fn: () => Promise<unknown>, message: string) => {
    setError('');
    setNotice('');
    setBusy(true);
    try {
      await fn();
      setNotice(message);
      await loadShares();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Action failed');
    } finally {
      setBusy(false);
    }
  };

  const importFile = async (file: File) => {
    setError('');
    setNotice('');
    try {
      const text = await file.text();
      const doc = JSON.parse(text) as ExportDocument;
      const res = await api.importUniverse(doc);
      setNotice(`Imported as "${res.universe.name}".`);
    } catch (err) {
      if (err instanceof SyntaxError) {
        setError('The selected file is not valid JSON.');
      } else {
        setError(err instanceof ApiError ? err.message : 'Import failed');
      }
    }
  };

  return (
    <div className="flex max-w-3xl flex-col gap-4">
      <section className="card flex flex-col gap-3">
        <h2 className="text-base font-semibold text-slate-900 dark:text-white">Read-only sharing</h2>
        {!readOnly ? (
          <div className="flex flex-wrap items-end gap-2">
            <div className="min-w-[220px] flex-1">
              <label className="label" htmlFor="share-email">Grantee email</label>
              <input id="share-email" type="email" className="input" value={email} onChange={(e) => setEmail(e.target.value)} />
            </div>
            <button
              className="btn-primary"
              disabled={busy || !email.trim()}
              onClick={() =>
                void act(async () => {
                  await api.addShare(universe.id, email.trim());
                  setEmail('');
                }, 'Access granted.')
              }
            >
              Grant read access
            </button>
          </div>
        ) : (
          <p className="text-xs text-slate-500 dark:text-slate-400">You have read-only access to this universe.</p>
        )}
        {shares.length === 0 ? (
          <p className="text-sm text-slate-500 dark:text-slate-400">Not shared with anyone.</p>
        ) : (
          <ul className="flex flex-col gap-1 text-sm">
            {shares.map((s) => (
              <li key={s.user_id} className="flex items-center justify-between rounded-lg border border-slate-200 px-3 py-2 dark:border-ink-700">
                <span>{s.email} <span className="text-xs text-slate-500">({s.username})</span></span>
                {!readOnly ? (
                  <button className="btn-ghost px-2 py-1 text-xs text-rose-600 dark:text-rose-400" onClick={() => void act(() => api.removeShare(universe.id, s.email), 'Access revoked.')}>
                    Revoke
                  </button>
                ) : null}
              </li>
            ))}
          </ul>
        )}
      </section>

      <section className="card flex flex-col gap-3">
        <h2 className="text-base font-semibold text-slate-900 dark:text-white">Import a universe</h2>
        <p className="text-xs text-slate-500 dark:text-slate-400">
          Import a versioned Chronos JSON document. It is validated before anything is written; the result becomes a new universe owned by you.
        </p>
        <input
          ref={fileRef}
          type="file"
          accept="application/json,.json"
          className="block w-full text-sm text-slate-600 dark:text-slate-300"
          onChange={(e) => {
            const file = e.target.files?.[0];
            if (file) void importFile(file);
            e.target.value = '';
          }}
        />
      </section>

      <section className="card flex flex-col gap-3">
        <h2 className="text-base font-semibold text-slate-900 dark:text-white">Lifecycle</h2>
        <div className="flex flex-wrap gap-2">
          {!readOnly ? (
            <>
              <button className="btn-secondary" disabled={busy} onClick={() => void act(() => api.archiveUniverse(universe.id).then((r) => onChanged(r.universe)), 'Universe archived.')}>
                Archive
              </button>
              <button className="btn-secondary" disabled={busy} onClick={() => void act(() => api.restoreUniverse(universe.id).then((r) => onChanged(r.universe)), 'Universe restored.')}>
                Restore
              </button>
              <button className="btn-danger" onClick={() => setDeleteOpen(true)}>Delete universe…</button>
            </>
          ) : null}
        </div>
      </section>

      {error ? <ErrorState message={error} /> : null}
      {notice ? <p className="text-sm text-emerald-600 dark:text-emerald-400">{notice}</p> : null}

      <ConfirmDialog
        open={deleteOpen}
        title="Delete universe"
        message={`This permanently deletes "${universe.name}" and every timeline, snapshot, event and job.`}
        requireText={universe.name}
        confirmLabel="Delete universe"
        onCancel={() => setDeleteOpen(false)}
        onConfirm={() => {
          setDeleteOpen(false);
          void act(async () => {
            await api.deleteUniverse(universe.id, universe.name);
            window.location.assign('/');
          }, 'Deleted.');
        }}
      />
    </div>
  );
}

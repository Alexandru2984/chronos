import { useRef, useState, type ChangeEvent } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { api, ApiError } from '../api/client';
import type { Universe } from '../api/types';
import { Badge, Button, buttonClass, ConfirmDialog, EmptyState, ErrorBanner, Loading, PageHeader, Tabs, TabPanel } from '../components/ui';
import { formatDate } from '../lib/format';
import { useLoad } from '../lib/useLoad';

export function DashboardPage() {
  const [tab, setTab] = useState('active');
  const archived = tab === 'archived';
  const { data, error, loading, reload } = useLoad(`universes:${tab}`, (signal) =>
    api.get<{ universes: Universe[] }>(`/universes?archived=${archived}`, signal),
  );
  const [busy, setBusy] = useState('');
  const [actionError, setActionError] = useState<unknown>();
  const [deleting, setDeleting] = useState<Universe>();
  const fileInput = useRef<HTMLInputElement>(null);
  const navigate = useNavigate();

  const act = async (label: string, action: () => Promise<unknown>) => {
    setBusy(label);
    setActionError(undefined);
    try {
      await action();
      reload();
    } catch (failure) {
      setActionError(failure);
    } finally {
      setBusy('');
    }
  };

  const importFile = async (event: ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0];
    event.target.value = '';
    if (!file) return;
    await act('import', async () => {
      if (file.size > 32 * 1024 * 1024) throw new ApiError(413, 'body_too_large', 'The file is larger than the 32 MiB import limit.');
      const created = await api.postRaw<Universe>('/universes/import', file);
      navigate(`/universes/${created.id}`);
    });
  };

  return (
    <>
      <PageHeader
        title="Universes"
        actions={
          <>
            <Button busy={busy === 'import'} onClick={() => fileInput.current?.click()}>
              Import
            </Button>
            <input ref={fileInput} type="file" accept="application/json,.json" className="sr-only" onChange={importFile} aria-label="Universe file to import" tabIndex={-1} />
            <Link to="/universes/new" className={buttonClass('primary')}>
              New universe
            </Link>
          </>
        }
      >
        Worlds you own or that were shared with you.
      </PageHeader>
      <Tabs tabs={[{ id: 'active', label: 'Active' }, { id: 'archived', label: 'Archived' }]} active={tab} onChange={setTab} />
      <div className="space-y-3">
        <ErrorBanner error={actionError} />
        <TabPanel id={tab} active={tab}>
          <ErrorBanner error={error} onRetry={reload} />
          {loading && !data && <Loading label="Loading universes…" />}
          {data && data.universes.length === 0 && (
            <EmptyState title={archived ? 'Nothing is archived' : 'No universes yet'}>
              {!archived && (
                <>
                  <Link className="text-accent underline" to="/universes/new">
                    Create your first universe
                  </Link>{' '}
                  or import one from a file.
                </>
              )}
            </EmptyState>
          )}
          <ul className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
            {data?.universes.map((u) => (
              <li key={u.id} className="card flex flex-col gap-3">
                <div className="min-w-0">
                  <h2 className="truncate text-lg font-semibold">
                    <Link className="hover:underline" to={`/universes/${u.id}`}>
                      {u.name}
                    </Link>
                  </h2>
                  <p className="line-clamp-2 min-h-10 text-sm text-muted">{u.description || 'No description.'}</p>
                </div>
                <p className="flex flex-wrap items-center gap-2 text-xs text-muted">
                  <Badge>{u.factionCount} factions</Badge>
                  <Badge>{u.timelineCount} timelines</Badge>
                  {u.role === 'viewer' && <Badge tone="accent">Read only · {u.ownerName}</Badge>}
                  <span>Updated {formatDate(u.updatedAt)}</span>
                </p>
                {u.role === 'owner' && (
                  <div className="mt-auto flex flex-wrap gap-2">
                    <Button small busy={busy === `dup:${u.id}`} onClick={() => act(`dup:${u.id}`, () => api.post(`/universes/${u.id}/duplicate`))} aria-label={`Duplicate ${u.name}`}>
                      Duplicate
                    </Button>
                    <Button small busy={busy === `arc:${u.id}`} onClick={() => act(`arc:${u.id}`, () => api.post(`/universes/${u.id}/${archived ? 'restore' : 'archive'}`))} aria-label={`${archived ? 'Restore' : 'Archive'} ${u.name}`}>
                      {archived ? 'Restore' : 'Archive'}
                    </Button>
                    <Button small variant="danger" onClick={() => setDeleting(u)} aria-label={`Delete ${u.name}`}>
                      Delete
                    </Button>
                  </div>
                )}
              </li>
            ))}
          </ul>
        </TabPanel>
      </div>
      <ConfirmDialog
        open={Boolean(deleting)}
        title="Delete universe"
        confirmLabel="Delete permanently"
        typeToConfirm={deleting?.name ?? ''}
        message={<>This removes <strong>{deleting?.name}</strong>, all its timelines and their history. It cannot be undone.</>}
        onClose={() => setDeleting(undefined)}
        onConfirm={async () => {
          await api.delete(`/universes/${deleting!.id}`);
          reload();
        }}
      />
    </>
  );
}

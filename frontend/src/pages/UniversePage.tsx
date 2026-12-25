import { useEffect, useState, type FormEvent } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { api } from '../api/client';
import type { Share, Timeline, Universe } from '../api/types';
import { TimelineGraph } from '../components/TimelineGraph';
import { Badge, Button, buttonClass, ConfirmDialog, ErrorBanner, Loading, Modal, PageHeader, TextAreaField, TextField } from '../components/ui';
import { formatCompact, formatDate, uniqueKey } from '../lib/format';
import { useLoad } from '../lib/useLoad';

function ShareDialog({ universeId, open, onClose }: { universeId: string; open: boolean; onClose: () => void }) {
  const [email, setEmail] = useState('');
  const [error, setError] = useState<unknown>();
  const shares = useLoad(`shares:${universeId}:${open}`, async (signal) =>
    open ? (await api.get<{ shares: Share[] }>(`/universes/${universeId}/shares`, signal)).shares : [],
  );
  const run = async (action: () => Promise<unknown>) => {
    setError(undefined);
    try {
      await action();
      shares.reload();
    } catch (failure) {
      setError(failure);
    }
  };
  const add = (event: FormEvent) => {
    event.preventDefault();
    void run(async () => {
      await api.post(`/universes/${universeId}/shares`, { email });
      setEmail('');
    });
  };
  return (
    <Modal title="Read-only sharing" open={open} onClose={onClose}>
      <p className="mb-3 text-sm text-muted">People you add can view timelines, history and comparisons. They cannot change anything.</p>
      <form onSubmit={add} className="mb-3 flex items-end gap-2">
        <TextField label="Email of a registered user" type="email" required value={email} onChange={(e) => setEmail(e.target.value)} wrapperClassName="flex-1" />
        <Button type="submit" variant="primary">
          Share
        </Button>
      </form>
      <ErrorBanner error={error ?? shares.error} />
      <ul className="space-y-2">
        {shares.data?.map((s) => (
          <li key={s.userId} className="flex items-center justify-between gap-2 text-sm">
            <span className="min-w-0 truncate">
              {s.displayName} <span className="text-muted">{s.email}</span>
            </span>
            <Button small variant="danger" onClick={() => run(() => api.delete(`/universes/${universeId}/shares/${s.userId}`))}>
              Revoke
            </Button>
          </li>
        ))}
        {shares.data?.length === 0 && <li className="text-sm text-muted">Only you can see this universe.</li>}
      </ul>
    </Modal>
  );
}

export function downloadJson(name: string, document_: unknown) {
  const url = URL.createObjectURL(new Blob([JSON.stringify(document_)], { type: 'application/json' }));
  const link = document.createElement('a');
  link.href = url;
  link.download = `${name}.chronos.json`;
  link.click();
  URL.revokeObjectURL(url);
}

function RootDialog({ universeId, open, onClose, onCreated }: { universeId: string; open: boolean; onClose: () => void; onCreated: () => void }) {
  const [name, setName] = useState('');
  const [description, setDescription] = useState('');
  const [error, setError] = useState<unknown>();
  const submit = async (event: FormEvent) => {
    event.preventDefault();
    setError(undefined);
    try {
      await api.post(`/universes/${universeId}/timelines`, { name, description });
      setName('');
      setDescription('');
      onCreated();
      onClose();
    } catch (failure) {
      setError(failure);
    }
  };
  return (
    <Modal title="New root timeline" open={open} onClose={onClose}>
      <form onSubmit={submit} className="space-y-3">
        <p className="text-sm text-muted">Starts again at tick 0 from the current universe definition.</p>
        <TextField label="Timeline name" required maxLength={100} value={name} onChange={(e) => setName(e.target.value)} />
        <TextAreaField label="Description" maxLength={2000} value={description} onChange={(e) => setDescription(e.target.value)} />
        <ErrorBanner error={error} />
        <div className="flex justify-end gap-2">
          <Button onClick={onClose}>Cancel</Button>
          <Button type="submit" variant="primary">
            Create
          </Button>
        </div>
      </form>
    </Modal>
  );
}

export default function UniversePage() {
  const { id = '' } = useParams();
  const navigate = useNavigate();
  const universe = useLoad(`universe:${id}`, (signal) => api.get<Universe>(`/universes/${id}`, signal));
  const timelines = useLoad(`timelines:${id}`, async (signal) => (await api.get<{ timelines: Timeline[] }>(`/universes/${id}/timelines`, signal)).timelines);
  const [selected, setSelected] = useState<string[]>([]);
  const [dialog, setDialog] = useState<'share' | 'delete' | 'root'>();
  const [error, setError] = useState<unknown>();
  const [busy, setBusy] = useState('');

  const running = timelines.data?.some((t) => t.activeJobId);
  const reloadTimelines = timelines.reload;
  useEffect(() => {
    if (!running) return;
    const timer = window.setInterval(reloadTimelines, 2000);
    return () => window.clearInterval(timer);
  }, [running, reloadTimelines]);

  if (universe.error) return <ErrorBanner error={universe.error} onRetry={universe.reload} />;
  const u = universe.data;
  if (!u) return <Loading />;
  const owner = u.role === 'owner';

  const act = async (label: string, action: () => Promise<unknown>) => {
    setBusy(label);
    setError(undefined);
    try {
      await action();
    } catch (failure) {
      setError(failure);
    } finally {
      setBusy('');
    }
  };
  const toggle = (timelineId: string) =>
    setSelected((s) => (s.includes(timelineId) ? s.filter((x) => x !== timelineId) : [...s, timelineId].slice(-6)));
  const byId = new Map(timelines.data?.map((t) => [t.id, t]));

  return (
    <>
      <PageHeader
        title={u.name}
        actions={
          <>
            {owner && !u.archivedAt && (
              <Link className={buttonClass('primary')} to={`/universes/${id}/edit`}>
                Edit universe
              </Link>
            )}
            <Button busy={busy === 'export'} onClick={() => act('export', async () => downloadJson(uniqueKey(u.name, []), await api.get(`/universes/${id}/export`)))}>
              Export
            </Button>
            {owner && (
              <>
                <Button onClick={() => setDialog('share')}>Share</Button>
                <Button busy={busy === 'duplicate'} onClick={() => act('duplicate', async () => navigate(`/universes/${(await api.post<Universe>(`/universes/${id}/duplicate`)).id}`))}>
                  Duplicate
                </Button>
                <Button
                  busy={busy === 'archive'}
                  onClick={() =>
                    act('archive', async () => {
                      universe.setData(await api.post<Universe>(`/universes/${id}/${u.archivedAt ? 'restore' : 'archive'}`));
                      timelines.reload();
                    })
                  }
                >
                  {u.archivedAt ? 'Restore' : 'Archive'}
                </Button>
                <Button variant="danger" onClick={() => setDialog('delete')}>
                  Delete
                </Button>
              </>
            )}
          </>
        }
      >
        <p>{u.description}</p>
        <p className="mt-1 flex flex-wrap items-center gap-2">
          <Badge>seed {u.seed}</Badge>
          <Badge>{u.factionCount} factions</Badge>
          <Badge>schema v{u.schemaVersion}</Badge>
          {!owner && <Badge tone="accent">Shared by {u.ownerName} · read only</Badge>}
          {u.archivedAt && <Badge tone="danger">Archived</Badge>}
          <span>Created {formatDate(u.createdAt)}</span>
        </p>
      </PageHeader>
      <ErrorBanner error={error ?? timelines.error} />

      <section aria-labelledby="timelines-heading" className="mt-4 space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h2 id="timelines-heading" className="text-lg font-semibold">
            Timelines
          </h2>
          <div className="flex flex-wrap gap-2">
            {owner && !u.archivedAt && <Button onClick={() => setDialog('root')}>New root timeline</Button>}
            <Button
              variant="primary"
              disabled={(timelines.data?.length ?? 0) < 2}
              onClick={() => navigate(`/universes/${id}/compare${selected.length ? `?ids=${selected.join(',')}` : ''}`)}
            >
              Compare{selected.length >= 2 ? ` ${selected.length} selected` : ''}
            </Button>
          </div>
        </div>
        {!timelines.data ? (
          <Loading />
        ) : (
          <>
            <TimelineGraph timelines={timelines.data} />
            <div className="card overflow-x-auto p-0 sm:p-0">
              <table className="data-table">
                <thead>
                  <tr>
                    <th scope="col">
                      <span className="sr-only">Select to compare</span>
                    </th>
                    <th scope="col">Name</th>
                    <th scope="col">Branched from</th>
                    <th scope="col">Tick</th>
                    <th scope="col">Population</th>
                    <th scope="col">Food</th>
                    <th scope="col">Stability</th>
                    <th scope="col">Status</th>
                  </tr>
                </thead>
                <tbody>
                  {timelines.data.map((t) => (
                    <tr key={t.id}>
                      <td>
                        <input type="checkbox" aria-label={`Select ${t.name}`} checked={selected.includes(t.id)} onChange={() => toggle(t.id)} />
                      </td>
                      <th scope="row">
                        <Link className="font-medium text-accent underline" to={`/timelines/${t.id}`}>
                          {t.name}
                        </Link>
                      </th>
                      <td>{t.parentId ? `${byId.get(t.parentId)?.name ?? '?'} @ ${t.forkTick}` : '—'}</td>
                      <td>{t.currentTick}</td>
                      <td>{formatCompact(t.totals.population)}</td>
                      <td>{formatCompact(t.totals.food)}</td>
                      <td>{t.totals.stability}</td>
                      <td>{t.activeJobId ? <Badge tone="accent">running</Badge> : t.status}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </>
        )}
      </section>

      <ShareDialog universeId={id} open={dialog === 'share'} onClose={() => setDialog(undefined)} />
      <RootDialog universeId={id} open={dialog === 'root'} onClose={() => setDialog(undefined)} onCreated={timelines.reload} />
      <ConfirmDialog
        open={dialog === 'delete'}
        title="Delete universe"
        confirmLabel="Delete permanently"
        typeToConfirm={u.name}
        message="This removes the universe, all its timelines and their history. It cannot be undone."
        onClose={() => setDialog(undefined)}
        onConfirm={async () => {
          await api.delete(`/universes/${id}`);
          navigate('/');
        }}
      />
    </>
  );
}

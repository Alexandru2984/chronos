import { useEffect, useState, type FormEvent } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { api } from '../api/client';
import type { Params, ReplayReport, Rule, Timeline, Universe } from '../api/types';
import { describeCondition, type FactionOption } from '../components/ConditionBuilder';
import { EventsPanel } from '../components/EventsPanel';
import { ForkDialog } from '../components/ForkDialog';
import { HistoryCharts, Inspector } from '../components/HistoryPanel';
import { ParamsEditor, RulesEditor } from '../components/RulesEditor';
import { SimulationPanel } from '../components/SimulationPanel';
import { Badge, Button, ConfirmDialog, ErrorBanner, IntField, Loading, Modal, PageHeader, Tabs, TabPanel, TextAreaField, TextField } from '../components/ui';
import { PARAM_INFO, PARAM_NAMES } from '../lib/definition';
import { useLoad } from '../lib/useLoad';

function RenameDialog({ timeline, open, onClose, onSaved }: { timeline: Timeline; open: boolean; onClose: () => void; onSaved: () => void }) {
  const [name, setName] = useState(timeline.name);
  const [description, setDescription] = useState(timeline.description);
  const [error, setError] = useState<unknown>();
  useEffect(() => {
    if (open) {
      setName(timeline.name);
      setDescription(timeline.description);
      setError(undefined);
    }
  }, [open, timeline.name, timeline.description]);
  const submit = async (event: FormEvent) => {
    event.preventDefault();
    try {
      await api.patch(`/timelines/${timeline.id}`, { name, description });
      onSaved();
      onClose();
    } catch (failure) {
      setError(failure);
    }
  };
  return (
    <Modal title="Rename timeline" open={open} onClose={onClose}>
      <form onSubmit={submit} className="space-y-3">
        <TextField label="Timeline name" required maxLength={100} value={name} onChange={(e) => setName(e.target.value)} />
        <TextAreaField label="Description" maxLength={2000} value={description} onChange={(e) => setDescription(e.target.value)} />
        <ErrorBanner error={error} />
        <div className="flex justify-end gap-2">
          <Button onClick={onClose}>Cancel</Button>
          <Button type="submit" variant="primary">
            Save
          </Button>
        </div>
      </form>
    </Modal>
  );
}

/** Laws of a timeline: editable only until it has ticks of its own. */
function RulesPanel({ timeline, factions, canEdit, onSaved }: { timeline: Timeline; factions: FactionOption[]; canEdit: boolean; onSaved: () => void }) {
  const [params, setParams] = useState<Params>(timeline.params);
  const [rules, setRules] = useState<Rule[]>(timeline.rules ?? []);
  const [seed, setSeed] = useState(timeline.seed);
  const [error, setError] = useState<unknown>();
  const [saved, setSaved] = useState(false);
  const [busy, setBusy] = useState(false);
  const editable = canEdit && timeline.currentTick === timeline.forkTick && !timeline.activeJobId;
  const names = Object.fromEntries(factions.map((f) => [f.key, f.name]));

  const save = async () => {
    setBusy(true);
    setError(undefined);
    try {
      await api.patch(`/timelines/${timeline.id}`, { params, rules, seed });
      setSaved(true);
      onSaved();
    } catch (failure) {
      setError(failure);
    } finally {
      setBusy(false);
    }
  };

  if (editable) {
    return (
      <div className="space-y-4">
        <p className="text-sm text-muted">These laws can still be changed because this timeline has not advanced on its own yet.</p>
        <section className="card space-y-3">
          <IntField label="Seed" min={-9007199254740991} max={9007199254740991} value={seed} onChange={setSeed} wrapperClassName="max-w-52" />
          <ParamsEditor value={params} onChange={setParams} />
        </section>
        <RulesEditor rules={rules} factions={factions} onChange={setRules} />
        <ErrorBanner error={error} />
        <div className="flex items-center gap-3">
          <Button variant="primary" busy={busy} onClick={save}>
            Save laws
          </Button>
          <p role="status" className="text-sm text-good">
            {saved ? 'Saved.' : ''}
          </p>
        </div>
      </div>
    );
  }
  return (
    <div className="space-y-4">
      {canEdit && <p className="text-sm text-muted">Laws are fixed once a timeline has advanced, so history can be replayed. Create a branch to change them.</p>}
      <section className="card">
        <dl className="grid gap-x-4 gap-y-2 text-sm sm:grid-cols-2 lg:grid-cols-3">
          <div className="flex justify-between gap-2">
            <dt className="text-muted">Seed</dt>
            <dd className="font-medium">{timeline.seed}</dd>
          </div>
          {PARAM_NAMES.map((name) => (
            <div key={name} className="flex justify-between gap-2">
              <dt className="text-muted">{PARAM_INFO[name].label}</dt>
              <dd className="font-medium tabular-nums">{timeline.params[name]}</dd>
            </div>
          ))}
        </dl>
      </section>
      <section className="card">
        <h3 className="mb-2 font-medium">Conditional rules</h3>
        {!timeline.rules?.length ? (
          <p className="text-sm text-muted">None.</p>
        ) : (
          <ul className="space-y-2 text-sm">
            {timeline.rules.map((r) => (
              <li key={r.id}>
                <span className="font-medium">{r.name}</span> <Badge>priority {r.priority}</Badge>
                <p className="text-muted">
                  {r.appliesTo ? `${names[r.appliesTo] ?? r.appliesTo}: ` : ''}
                  {r.condition ? `when ${describeCondition(r.condition, names)}, ` : 'always, '}
                  {r.actions.map((a) => `${a.operation} ${PARAM_INFO[a.parameter].label.toLowerCase()} ${a.value}`).join('; ')}
                </p>
              </li>
            ))}
          </ul>
        )}
      </section>
    </div>
  );
}

function ReplayPanel({ timeline }: { timeline: Timeline }) {
  const [report, setReport] = useState<ReplayReport>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>();
  useEffect(() => setReport(undefined), [timeline.hash]);
  const run = async () => {
    setBusy(true);
    setError(undefined);
    try {
      setReport(await api.post<ReplayReport>(`/timelines/${timeline.id}/replay`));
    } catch (failure) {
      setError(failure);
    } finally {
      setBusy(false);
    }
  };
  return (
    <section className="card space-y-3">
      <p className="text-sm text-muted">
        Re-simulates this timeline from tick 0 through its ancestors’ laws and events, and checks every tick against the
        recorded history. Nothing is modified.
      </p>
      <Button variant="primary" busy={busy} onClick={run}>
        Verify by replay
      </Button>
      <ErrorBanner error={error} />
      {report && (
        <div role="status" className="space-y-1 text-sm">
          <p className={`font-semibold ${report.verified ? 'text-good' : 'text-danger'}`}>
            {report.verified
              ? `Verified: ${report.toTick} ticks reproduced exactly.`
              : `Mismatch${report.firstMismatchTick !== null ? ` starting at tick ${report.firstMismatchTick}` : ' in the event log'}.`}
          </p>
          <p className="break-all text-muted">
            Recorded <code>{report.storedHash}</code>
          </p>
          <p className="break-all text-muted">
            Replayed <code>{report.hash}</code>
          </p>
        </div>
      )}
    </section>
  );
}

export default function TimelinePage() {
  const { id = '' } = useParams();
  const navigate = useNavigate();
  const loaded = useLoad(`timeline:${id}`, (signal) => api.get<Timeline>(`/timelines/${id}`, signal));
  const universeId = loaded.data?.universeId;
  const universe = useLoad(`timeline-universe:${universeId ?? ''}`, async (signal) =>
    universeId ? api.get<Universe>(`/universes/${universeId}`, signal) : undefined,
  );
  const [tab, setTab] = useState('overview');
  const [forkTick, setForkTick] = useState<number>();
  const [dialog, setDialog] = useState<'rename' | 'delete'>();
  const [error, setError] = useState<unknown>();

  if (loaded.error) return <ErrorBanner error={loaded.error} onRetry={loaded.reload} />;
  const timeline = loaded.data;
  if (universe.error) return <ErrorBanner error={universe.error} onRetry={universe.reload} />;
  if (!timeline || !universe.data) return <Loading />;

  const canEdit = timeline.role === 'owner' && !universe.data.archivedAt;
  const factions: FactionOption[] = Object.entries(timeline.factions ?? {})
    .map(([key, meta]) => ({ key, name: meta.name }))
    .sort((a, b) => (a.key < b.key ? -1 : 1));

  const setStatus = async (status: 'active' | 'archived') => {
    setError(undefined);
    try {
      loaded.setData(await api.patch<Timeline>(`/timelines/${id}`, { status }));
    } catch (failure) {
      setError(failure);
    }
  };

  return (
    <>
      <nav aria-label="Breadcrumb" className="mb-2 text-sm">
        <Link className="text-accent underline" to={`/universes/${timeline.universeId}`}>
          {universe.data.name}
        </Link>
      </nav>
      <PageHeader
        title={timeline.name}
        actions={
          <>
            {canEdit && (
              <>
                <Button variant="primary" onClick={() => setForkTick(timeline.currentTick)}>
                  Branch
                </Button>
                <Button onClick={() => setDialog('rename')}>Rename</Button>
                <Button onClick={() => setStatus(timeline.status === 'active' ? 'archived' : 'active')}>
                  {timeline.status === 'active' ? 'Archive' : 'Unarchive'}
                </Button>
                <Button variant="danger" onClick={() => setDialog('delete')}>
                  Delete
                </Button>
              </>
            )}
          </>
        }
      >
        <p>{timeline.description}</p>
        <p className="mt-1 flex flex-wrap items-center gap-2">
          {timeline.parentId ? (
            <span>
              Branched at tick {timeline.forkTick} from{' '}
              <Link className="text-accent underline" to={`/timelines/${timeline.parentId}`}>
                its parent
              </Link>
            </span>
          ) : (
            <span>Root timeline</span>
          )}
          {timeline.status === 'archived' && <Badge>archived</Badge>}
          {universe.data.archivedAt && <Badge tone="danger">universe archived</Badge>}
          {timeline.role === 'viewer' && <Badge tone="accent">read only</Badge>}
        </p>
      </PageHeader>
      <ErrorBanner error={error} />

      <div className="space-y-5">
        <SimulationPanel timeline={timeline} canRun={canEdit && timeline.status === 'active'} onChange={loaded.reload} />
        <div>
          <Tabs
            active={tab}
            onChange={setTab}
            tabs={[
              { id: 'overview', label: 'Overview' },
              { id: 'history', label: 'History' },
              { id: 'events', label: 'Events' },
              { id: 'rules', label: 'Laws' },
              { id: 'replay', label: 'Replay' },
            ]}
          />
          <TabPanel id="overview" active={tab}>
            <HistoryCharts timeline={timeline} />
          </TabPanel>
          <TabPanel id="history" active={tab}>
            <Inspector timeline={timeline} onBranch={canEdit ? setForkTick : undefined} />
          </TabPanel>
          <TabPanel id="events" active={tab}>
            <EventsPanel timeline={timeline} factions={factions} canEdit={canEdit && timeline.status === 'active'} />
          </TabPanel>
          <TabPanel id="rules" active={tab}>
            <RulesPanel key={timeline.id} timeline={timeline} factions={factions} canEdit={canEdit} onSaved={loaded.reload} />
          </TabPanel>
          <TabPanel id="replay" active={tab}>
            <ReplayPanel timeline={timeline} />
          </TabPanel>
        </div>
      </div>

      <ForkDialog
        timeline={timeline}
        factions={factions}
        tick={forkTick}
        onClose={() => setForkTick(undefined)}
        onForked={(child) => {
          setForkTick(undefined);
          setTab('overview');
          navigate(`/timelines/${child.id}`);
        }}
      />
      <RenameDialog timeline={timeline} open={dialog === 'rename'} onClose={() => setDialog(undefined)} onSaved={loaded.reload} />
      <ConfirmDialog
        open={dialog === 'delete'}
        title="Delete timeline"
        confirmLabel="Delete timeline"
        message={<>Delete <strong>{timeline.name}</strong> and its history? Branches must be deleted first.</>}
        onClose={() => setDialog(undefined)}
        onConfirm={async () => {
          await api.delete(`/timelines/${id}`);
          navigate(`/universes/${timeline.universeId}`);
        }}
      />
    </>
  );
}

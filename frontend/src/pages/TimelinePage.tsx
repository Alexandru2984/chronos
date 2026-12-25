import { useCallback, useEffect, useRef, useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { api } from '../api/client';
import { EventEditor } from '../components/EventEditor';
import { MetricsChart } from '../components/MetricsChart';
import { RulesEditor } from '../components/RulesEditor';
import { Alert, ConfirmDialog, Field, Loading, PageHeader, Panel, Tabs } from '../components/ui';
import type { EventExecution, JobProgress, Rules, SimulationJob, Snapshot, Timeline } from '../types';

export function TimelinePage() {
  const { id } = useParams<{ id: string }>();
  const navigate = useNavigate();
  const [timeline, setTimeline] = useState<Timeline | null>(null);
  const [access, setAccess] = useState<'owner' | 'read'>('owner');
  const [snapshots, setSnapshots] = useState<Snapshot[]>([]);
  const [executions, setExecutions] = useState<EventExecution[]>([]);
  const [activeJob, setActiveJob] = useState<SimulationJob | null>(null);
  const [progress, setProgress] = useState<JobProgress | null>(null);
  const [tab, setTab] = useState('charts');
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [runTicks, setRunTicks] = useState(10);
  const [selectedTick, setSelectedTick] = useState<number | null>(null);
  const [forkTick, setForkTick] = useState<number>(0);
  const [forkName, setForkName] = useState('');
  const [busy, setBusy] = useState(false);
  const [confirmDelete, setConfirmDelete] = useState(false);
  const esRef = useRef<EventSource | null>(null);

  const load = useCallback(async () => {
    if (!id) return;
    setLoading(true);
    setError('');
    try {
      const [tl, snaps, execs] = await Promise.all([
        api.getTimeline(id),
        api.listSnapshots(id),
        api.listExecutions(id),
      ]);
      const uni = await api.getUniverse(tl.timeline.universe_id);
      setTimeline(tl.timeline);
      setAccess(uni.universe.access);
      setSnapshots(snaps.snapshots);
      setExecutions(execs.executions);
      setSelectedTick((prev) => prev ?? tl.timeline.current_tick);
      setForkTick(tl.timeline.current_tick);
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Could not load timeline');
    } finally {
      setLoading(false);
    }
  }, [id]);

  useEffect(() => {
    void load();
  }, [load]);

  const attachStream = useCallback((jobId: string) => {
    esRef.current?.close();
    const es = new EventSource(`/api/v1/jobs/${jobId}/stream`, { withCredentials: true });
    esRef.current = es;
    const onProgress = (ev: MessageEvent) => {
      const data = JSON.parse(ev.data) as JobProgress;
      setProgress(data);
    };
    const onDone = (ev: MessageEvent) => {
      const data = JSON.parse(ev.data) as JobProgress;
      setProgress(data);
      setActiveJob(null);
      es.close();
      esRef.current = null;
      void load();
    };
    es.addEventListener('progress', onProgress);
    es.addEventListener('done', onDone);
    es.onerror = () => {
      if (es.readyState === EventSource.CLOSED) {
        setActiveJob(null);
        void load();
      }
    };
  }, [load]);

  useEffect(() => {
    return () => {
      esRef.current?.close();
    };
  }, []);

  const startSimulation = async (targetTick?: number) => {
    if (!timeline) return;
    setError('');
    setNotice('');
    setBusy(true);
    try {
      const res = await api.simulate(timeline.id, targetTick);
      setActiveJob(res.job);
      setProgress({
        job_id: res.job.id,
        timeline_id: timeline.id,
        status: res.job.status,
        tick: res.job.from_tick,
        target_tick: res.job.target_tick,
        progressed_ticks: 0,
        state_hash: res.job.last_hash,
        timestamp: Date.now(),
      });
      attachStream(res.job.id);
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Could not start simulation');
    } finally {
      setBusy(false);
    }
  };

  const cancel = async () => {
    if (!activeJob) return;
    try {
      const res = await api.cancelJob(activeJob.id);
      setActiveJob(null);
      setNotice(`Job cancelled at tick ${res.job.from_tick + res.job.progressed_ticks}.`);
      void load();
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Could not cancel job');
    }
  };

  const fork = async () => {
    if (!timeline) return;
    setError('');
    setBusy(true);
    try {
      const res = await api.forkTimeline(timeline.id, forkTick, forkName || `Branch at tick ${forkTick}`);
      navigate(`/timelines/${res.timeline.id}`);
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Could not fork timeline');
    } finally {
      setBusy(false);
    }
  };

  const saveRules = async (rules: Rules) => {
    if (!timeline) return;
    setError('');
    try {
      await api.putTimelineRules(timeline.id, rules);
      setNotice('Timeline rules saved.');
      await load();
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Could not save rules');
    }
  };

  const series = snapshots.map((s) => {
    const totals = s.state.factions.reduce(
      (acc, f) => ({
        population: acc.population + f.population,
        food: acc.food + f.food,
        energy: acc.energy + f.energy,
        materials: acc.materials + f.materials,
        technology: acc.technology + f.technology,
        stability: acc.stability + f.stability,
      }),
      { population: 0, food: 0, energy: 0, materials: 0, technology: 0, stability: 0 },
    );
    return { tick: s.tick, timeline_id: timeline?.id ?? '', ...totals };
  });

  const selectedSnapshot = snapshots.find((s) => s.tick === selectedTick) ?? snapshots[snapshots.length - 1];

  if (loading) return <Loading label="Loading timeline…" />;
  if (!timeline) return <Alert kind="error">{error || 'Timeline not found'}</Alert>;
  const owner = access === 'owner';
  const readOnly = !owner;

  return (
    <div>
      <PageHeader
        title={timeline.name}
        subtitle={`${timeline.parent_timeline_id ? `Forked at tick ${timeline.fork_tick}` : 'Root timeline'} · ${timeline.status}`}
        actions={
          <>
            <Link to={`/universes/${timeline.universe_id}`} className="ch-btn text-xs no-underline">← Universe</Link>
            <Link to="/compare" className="ch-btn text-xs no-underline" state={{ selected: [timeline.id] }}>Compare</Link>
            {owner && (
              <>
                <button className="ch-btn ch-btn-primary text-xs" onClick={() => void startSimulation()} disabled={activeJob !== null || busy || timeline.status === 'archived'}>Step +1</button>
                <button className="ch-btn text-xs" onClick={() => setConfirmDelete(true)}>Delete</button>
              </>
            )}
          </>
        }
      />
      {error && <div className="mb-4"><Alert kind="error">{error}</Alert></div>}
      {notice && <div className="mb-4"><Alert kind="success">{notice}</Alert></div>}

      <Panel className="mb-5">
        <div className="flex flex-col gap-4 lg:flex-row lg:items-end lg:justify-between">
          <div className="flex flex-wrap gap-6 items-center">
            <div>
              <div className="text-xs uppercase font-semibold" style={{ color: 'var(--muted)' }}>Current tick</div>
              <div className="text-2xl font-extrabold ch-mono">{progress?.tick ?? timeline.current_tick}</div>
            </div>
            <div>
              <div className="text-xs uppercase font-semibold" style={{ color: 'var(--muted)' }}>Head state hash</div>
              <div className="text-xs ch-mono max-w-xs truncate" title={timeline.head_hash}>{timeline.head_hash || '—'}</div>
            </div>
          </div>
          <div className="flex flex-wrap items-end gap-2">
            <Field label="Ticks to advance" htmlFor="sim-target">
              <input
                id="sim-target"
                type="number"
                min={timeline.current_tick + 1}
                max={timeline.current_tick + 1000}
                className="ch-input w-36"
                value={runTicks}
                onChange={(e) => setRunTicks(Math.max(1, Math.trunc(Number(e.target.value) || 1)))}
              />
            </Field>
            <button
              className="ch-btn ch-btn-primary"
              onClick={() => void startSimulation(timeline.current_tick + runTicks)}
              disabled={activeJob !== null || busy || timeline.status === 'archived'}
            >
              Run {runTicks} ticks
            </button>
            {activeJob && <button className="ch-btn ch-btn-danger" onClick={() => void cancel()}>Cancel</button>}
          </div>
        </div>
        {activeJob && progress && (
          <div className="mt-4">
            <div className="flex justify-between text-xs mb-1" style={{ color: 'var(--muted)' }}>
              <span>Simulating… {progress.progressed_ticks} / {progress.target_tick - activeJob.from_tick} ticks</span>
              <span className="ch-mono">{progress.state_hash.slice(0, 12)}</span>
            </div>
            <div className="h-2 rounded-full overflow-hidden" style={{ background: 'var(--surface-alt)' }}>
              <div
                className="h-full transition-all"
                style={{
                  width: `${Math.min(100, (progress.progressed_ticks / Math.max(1, progress.target_tick - activeJob.from_tick)) * 100)}%`,
                  background: 'var(--accent)',
                }}
              />
            </div>
          </div>
        )}
      </Panel>

      <Tabs
        active={tab}
        onChange={setTab}
        tabs={[
          { id: 'charts', label: 'Evolution' },
          { id: 'snapshots', label: 'Snapshots' },
          { id: 'fork', label: 'Branch timeline' },
          { id: 'events', label: 'Events' },
          { id: 'rules', label: 'Rules' },
          { id: 'executions', label: 'Event history' },
        ]}
      />

      {tab === 'charts' && (
        <div className="space-y-4">
          <Panel>
            <h2 className="text-lg font-bold mb-3">Aggregated resources over time</h2>
            <MetricsChart series={series} />
          </Panel>
          <Panel>
            <h2 className="text-lg font-bold mb-3">Current factions</h2>
            <div className="overflow-x-auto">
              <table className="w-full text-sm">
                <thead>
                  <tr className="text-left text-xs uppercase" style={{ color: 'var(--muted)' }}>
                    <th className="p-2">Faction</th><th>Pop</th><th>Food</th><th>Energy</th><th>Materials</th><th>Tech</th><th>Stability</th>
                  </tr>
                </thead>
                <tbody>
                  {selectedSnapshot?.state.factions.map((f) => (
                    <tr key={f.id} className="border-t" style={{ borderColor: 'var(--border)' }}>
                      <td className="p-2 font-semibold">{f.name} <span className="text-xs ch-mono" style={{ color: 'var(--muted)' }}>({f.id})</span></td>
                      <td>{f.population}</td><td>{f.food}</td><td>{f.energy}</td><td>{f.materials}</td><td>{f.technology}</td><td>{f.stability}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </Panel>
        </div>
      )}

      {tab === 'snapshots' && (
        <Panel className="space-y-4">
          <div className="flex flex-wrap items-end gap-3">
            <Field label="Inspect committed tick" htmlFor="snap-tick">
              <select
                id="snap-tick"
                className="ch-select w-48"
                value={selectedSnapshot?.tick ?? 0}
                onChange={(e) => setSelectedTick(Number(e.target.value))}
              >
                {snapshots.map((s) => <option key={s.tick} value={s.tick}>Tick {s.tick}</option>)}
              </select>
            </Field>
            {selectedSnapshot && <div className="text-xs ch-mono break-all" style={{ color: 'var(--muted)' }}>SHA-256: {selectedSnapshot.state_hash}</div>}
          </div>
          {selectedSnapshot && (
            <>
              <h3 className="font-bold">Factions at tick {selectedSnapshot.tick}</h3>
              <div className="overflow-x-auto">
                <table className="w-full text-sm">
                  <thead>
                    <tr className="text-left text-xs uppercase" style={{ color: 'var(--muted)' }}>
                      <th className="p-2">Faction</th><th>Pop</th><th>Food</th><th>Energy</th><th>Materials</th><th>Tech</th><th>Stability</th>
                    </tr>
                  </thead>
                  <tbody>
                    {selectedSnapshot.state.factions.map((f) => (
                      <tr key={f.id} className="border-t" style={{ borderColor: 'var(--border)' }}>
                        <td className="p-2 font-semibold">{f.name}</td>
                        <td>{f.population}</td><td>{f.food}</td><td>{f.energy}</td><td>{f.materials}</td><td>{f.technology}</td><td>{f.stability}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
              <h3 className="font-bold">Diplomacy</h3>
              <div className="flex flex-wrap gap-2">
                {selectedSnapshot.state.relationships.map((r) => (
                  <span key={`${r.source_faction_id}-${r.target_faction_id}`} className="ch-tag">
                    {r.source_faction_id} → {r.target_faction_id}: {r.score} ({r.status})
                  </span>
                ))}
                {selectedSnapshot.state.relationships.length === 0 && <span style={{ color: 'var(--muted)' }}>No relationships</span>}
              </div>
              <button
                className="ch-btn text-xs"
                onClick={() => { setForkTick(selectedSnapshot.tick); setTab('fork'); }}
              >
                Branch from tick {selectedSnapshot.tick}
              </button>
            </>
          )}
        </Panel>
      )}

      {tab === 'fork' && (
        <Panel className="space-y-4 max-w-xl">
          <h2 className="text-lg font-bold">Branch from history</h2>
          <p className="text-sm" style={{ color: 'var(--muted)' }}>
            The child timeline inherits the exact committed state of this timeline at the chosen tick.
            Subsequent changes are completely isolated from the parent.
          </p>
          <Field label="Fork tick" htmlFor="fork-tick">
            <input
              id="fork-tick"
              type="number"
              min={0}
              max={timeline.current_tick}
              className="ch-input w-40"
              value={forkTick}
              onChange={(e) => setForkTick(Math.max(0, Math.min(timeline.current_tick, Math.trunc(Number(e.target.value) || 0))))}
            />
          </Field>
          <Field label="New timeline name" htmlFor="fork-name">
            <input id="fork-name" className="ch-input" placeholder={`Branch at tick ${forkTick}`} value={forkName} onChange={(e) => setForkName(e.target.value)} />
          </Field>
          <button className="ch-btn ch-btn-primary" onClick={() => void fork()} disabled={busy || readOnly}>
            {busy ? 'Branching…' : 'Create branch'}
          </button>
          {readOnly && <Alert kind="info">Read-only access: branching and simulation require ownership.</Alert>}
        </Panel>
      )}

      {tab === 'events' && (
        <EventEditor
          timelineId={timeline.id}
          events={timeline.events ?? []}
          factions={selectedSnapshot?.state.factions ?? []}
          readOnly={readOnly}
          onChanged={() => void load()}
        />
      )}

      {tab === 'rules' && (
        <div className="space-y-4">
          <RulesEditor rules={timeline.rules} factions={selectedSnapshot?.state.factions ?? []} onChange={(r) => setTimeline({ ...timeline, rules: r })} disabled={readOnly} />
          {!readOnly && <button className="ch-btn ch-btn-primary" onClick={() => void saveRules(timeline.rules)}>Save timeline rules</button>}
        </div>
      )}

      {tab === 'executions' && (
        <Panel>
          <h2 className="text-lg font-bold mb-3">Executed event history</h2>
          {executions.length === 0 ? (
            <p className="text-sm" style={{ color: 'var(--muted)' }}>No events have executed yet.</p>
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full text-sm">
                <thead>
                  <tr className="text-left text-xs uppercase" style={{ color: 'var(--muted)' }}>
                    <th className="p-2">Tick</th><th>Event</th><th>ID</th><th>Source</th><th>Effects</th>
                  </tr>
                </thead>
                <tbody>
                  {executions.map((ex) => (
                    <tr key={ex.id} className="border-t" style={{ borderColor: 'var(--border)' }}>
                      <td className="p-2 ch-mono">{ex.tick}</td>
                      <td className="font-semibold">{ex.event_name}</td>
                      <td className="ch-mono text-xs">{ex.event_id}</td>
                      <td>{ex.source}</td>
                      <td className="text-xs">{ex.effects.map((e) => `${e.resource} ${e.delta >= 0 ? '+' : ''}${e.delta}`).join(', ')}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </Panel>
      )}

      <ConfirmDialog
        open={confirmDelete}
        title="Delete timeline"
        message="Delete this leaf timeline and all its snapshots? Parent and sibling timelines are unaffected."
        confirmLabel="Delete timeline"
        onConfirm={() => void api.deleteTimeline(timeline.id).then(() => navigate(`/universes/${timeline.universe_id}`)).catch((e) => setError(e instanceof Error ? e.message : 'Delete failed'))}
        onCancel={() => setConfirmDelete(false)}
      />
    </div>
  );
}

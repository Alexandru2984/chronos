import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import ReactFlow, { Background, Controls, MiniMap, type Edge, type Node } from 'reactflow';
import 'reactflow/dist/style.css';
import { api, ApiError, openJobStream, type JobProgress } from '../../api/client';
import type { Job, Snapshot, SnapshotInfo, Timeline, Universe } from '../../api/types';
import { Badge, ConfirmDialog, EmptyState, ErrorState, Modal, ProgressBar, Spinner } from '../../components/ui';

export function TimelinesTab({
  universe,
  timelines,
  readOnly,
  onChanged,
}: {
  universe: Universe;
  timelines: Timeline[];
  readOnly: boolean;
  onChanged: () => void | Promise<void>;
}) {
  const [selectedId, setSelectedId] = useState(timelines[0]?.id ?? '');
  const [optimistic, setOptimistic] = useState<Timeline | null>(null);
  const allTimelines = useMemo(
    () => (optimistic && !timelines.some((t) => t.id === optimistic.id) ? [...timelines, optimistic] : timelines),
    [timelines, optimistic],
  );
  const selected = allTimelines.find((t) => t.id === selectedId) ?? allTimelines[0];

  const depth = useMemo(() => {
    const map: Record<string, number> = {};
    const compute = (t: Timeline): number => {
      if (map[t.id] !== undefined) return map[t.id];
      const d = t.parent_id ? (map[t.parent_id] ?? 0) + 1 : 0;
      map[t.id] = d;
      return d;
    };
    allTimelines.forEach(compute);
    return map;
  }, [allTimelines]);

  const nodes: Node[] = useMemo(() => {
    const counters: Record<number, number> = {};
    return allTimelines.map((t) => {
      const d = depth[t.id] ?? 0;
      const row = counters[d] ?? 0;
      counters[d] = row + 1;
      return {
        id: t.id,
        position: { x: d * 280, y: row * 130 },
        data: {
          label: (
            <div className="text-xs">
              <div className="font-semibold">{t.name}</div>
              <div className="opacity-80">tick {t.current_tick} · {t.status}</div>
            </div>
          ),
        },
        style: {
          border: t.id === selected?.id ? '2px solid #0ea5e9' : '1px solid #94a3b8',
          borderRadius: 8,
          padding: '8px 12px',
          width: 220,
          background: t.status === 'archived' ? '#fef3c7' : '#ffffff',
          color: '#0f172a',
        },
      };
    });
  }, [allTimelines, depth, selected?.id]);

  const edges: Edge[] = useMemo(
    () =>
      allTimelines
        .filter((t) => t.parent_id)
        .map((t) => ({
          id: `${t.parent_id}->${t.id}`,
          source: t.parent_id as string,
          target: t.id,
          animated: true,
          style: { stroke: '#64748b' },
        })),
    [allTimelines],
  );

  const [forkOpen, setForkOpen] = useState(false);
  const [forkTick, setForkTick] = useState(0);
  const [forkName, setForkName] = useState('');
  const [renameOpen, setRenameOpen] = useState(false);
  const [renameValue, setRenameValue] = useState('');
  const [deleteTarget, setDeleteTarget] = useState<Timeline | null>(null);
  const [error, setError] = useState('');

  useEffect(() => {
    if (selected) {
      setForkTick(selected.current_tick);
    }
  }, [selected?.id]);

  const createFork = async () => {
    if (!selected) return;
    setError('');
    try {
      const res = await api.forkTimeline(selected.id, forkTick, forkName.trim() || `Fork of ${selected.name}`, '');
      setForkOpen(false);
      setForkName('');
      setOptimistic(res.timeline);
      setSelectedId(res.timeline.id);
      onChanged();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Fork failed');
    }
  };

  const rename = async () => {
    if (!selected) return;
    setError('');
    try {
      await api.patchTimeline(selected.id, { name: renameValue.trim() || selected.name });
      setRenameOpen(false);
      onChanged();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Rename failed');
    }
  };

  const remove = async () => {
    if (!deleteTarget) return;
    setError('');
    try {
      await api.deleteTimeline(deleteTarget.id, deleteTarget.name);
      setDeleteTarget(null);
      onChanged();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Delete failed');
    }
  };

  return (
    <div className="flex flex-col gap-4">
      <div className="card">
        <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
          <h2 className="text-base font-semibold text-slate-900 dark:text-white">Timeline graph</h2>
          {!readOnly && selected ? (
            <div className="flex gap-2">
              <button className="btn-secondary px-3 py-1.5 text-xs" onClick={() => { setForkName(''); setForkTick(selected.current_tick); setForkOpen(true); }}>
                Fork here
              </button>
              <button className="btn-secondary px-3 py-1.5 text-xs" onClick={() => { setRenameValue(selected.name); setRenameOpen(true); }}>
                Rename
              </button>
            </div>
          ) : null}
        </div>
        {allTimelines.length === 0 ? (
          <EmptyState title="No timelines" hint="Timelines are created when a universe is created." />
        ) : (
          <div className="h-[320px] overflow-hidden rounded-lg border border-slate-200 bg-slate-50 dark:border-ink-700 dark:bg-ink-950">
            <ReactFlow
              nodes={nodes}
              edges={edges}
              onNodeClick={(_, node) => setSelectedId(node.id)}
              fitView
              proOptions={{ hideAttribution: true }}
            >
              <Background />
              <Controls showInteractive={false} />
              <MiniMap pannable zoomable className="dark:!bg-ink-900" />
            </ReactFlow>
          </div>
        )}
      </div>

      {error ? <ErrorState message={error} /> : null}

      {selected ? (
        <div className="grid grid-cols-1 gap-4 xl:grid-cols-2">
          <SimulationPanel timeline={selected} readOnly={readOnly} onChanged={onChanged} />
          <SnapshotInspector timeline={selected} />
        </div>
      ) : null}

      <div className="card overflow-x-auto">
        <h2 className="mb-2 text-base font-semibold text-slate-900 dark:text-white">All timelines</h2>
        <table className="w-full min-w-[620px] border-collapse">
          <thead>
            <tr className="border-b border-slate-200 dark:border-ink-800">
              <th className="th">Name</th>
              <th className="th">Parent</th>
              <th className="th">Fork tick</th>
              <th className="th">Current tick</th>
              <th className="th">Status</th>
              {!readOnly ? <th className="th" /> : null}
            </tr>
          </thead>
          <tbody>
            {allTimelines.map((t) => (
              <tr key={t.id} className="border-b border-slate-100 dark:border-ink-800/60">
                <td className="td">
                  <button className="font-medium text-accent-600 hover:underline dark:text-accent-300" onClick={() => setSelectedId(t.id)}>
                    {t.name}
                  </button>
                </td>
                <td className="td text-xs">{t.parent_id ? allTimelines.find((p) => p.id === t.parent_id)?.name ?? '—' : 'root'}</td>
                <td className="td font-mono text-xs">{t.fork_tick}</td>
                <td className="td font-mono text-xs">{t.current_tick}</td>
                <td className="td"><Badge tone={t.status === 'active' ? 'green' : 'amber'}>{t.status}</Badge></td>
                {!readOnly ? (
                  <td className="td text-right">
                    <button className="btn-ghost px-2 py-1 text-xs" onClick={() => { setForkName(''); setForkTick(t.current_tick); setSelectedId(t.id); setForkOpen(true); }}>
                      Fork
                    </button>
                    <button className="btn-ghost px-2 py-1 text-xs text-rose-600 dark:text-rose-400" onClick={() => setDeleteTarget(t)}>
                      Delete
                    </button>
                  </td>
                ) : null}
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      <Modal open={forkOpen} onClose={() => setForkOpen(false)} title={`Fork ${selected?.name ?? ''}`}>
        <div className="flex flex-col gap-3">
          <div>
            <label className="label">Name</label>
            <input aria-label="Fork name" className="input" value={forkName} placeholder={`Fork of ${selected?.name}`} onChange={(e) => setForkName(e.target.value)} />
          </div>
          <div>
            <label className="label">Fork tick (0..{selected?.current_tick})</label>
            <input
              type="number"
              aria-label="Fork tick"
              className="input font-mono"
              min={0}
              max={selected?.current_tick ?? 0}
              value={forkTick}
              onChange={(e) => setForkTick(Math.max(0, Math.min(selected?.current_tick ?? 0, Number(e.target.value))))}
            />
            <p className="mt-1 text-xs text-slate-500 dark:text-slate-400">The child inherits the exact committed state at this tick.</p>
          </div>
          <div className="flex justify-end gap-2">
            <button className="btn-secondary" onClick={() => setForkOpen(false)}>Cancel</button>
            <button className="btn-primary" onClick={() => void createFork()}>Create branch</button>
          </div>
        </div>
      </Modal>

      <Modal open={renameOpen} onClose={() => setRenameOpen(false)} title="Rename timeline">
        <div className="flex flex-col gap-3">
          <div>
            <label className="label">Name</label>
            <input aria-label="Timeline name" className="input" value={renameValue} onChange={(e) => setRenameValue(e.target.value)} maxLength={200} />
          </div>
          <div className="flex justify-end gap-2">
            <button className="btn-secondary" onClick={() => setRenameOpen(false)}>Cancel</button>
            <button className="btn-primary" onClick={() => void rename()}>Save</button>
          </div>
        </div>
      </Modal>

      <ConfirmDialog
        open={deleteTarget !== null}
        title="Delete timeline"
        message={`Delete "${deleteTarget?.name}" and all of its snapshots and event history? This cannot be undone.`}
        requireText={deleteTarget?.name}
        confirmLabel="Delete timeline"
        onCancel={() => setDeleteTarget(null)}
        onConfirm={() => void remove()}
      />
    </div>
  );
}

function SimulationPanel({ timeline, readOnly, onChanged }: { timeline: Timeline; readOnly: boolean; onChanged: () => void | Promise<void> }) {
  const [ticks, setTicks] = useState(10);
  const [jobs, setJobs] = useState<Job[] | null>(null);
  const [progress, setProgress] = useState<JobProgress | null>(null);
  const [error, setError] = useState('');
  const [running, setRunning] = useState(false);
  const [activeJobId, setActiveJobId] = useState<string | null>(null);
  const [targetTick, setTargetTick] = useState(0);
  const streamRef = useRef<EventSource | null>(null);

  useEffect(() => {
    return () => {
      streamRef.current?.close();
    };
  }, []);

  const loadJobs = useCallback(async () => {
    try {
      const res = await api.listJobs(timeline.id);
      setJobs(res.jobs);
    } catch {
      /* non-fatal */
    }
  }, [timeline.id]);

  useEffect(() => {
    void loadJobs();
  }, [loadJobs]);

  // Polling closes the SSE startup race for very short jobs: the stream is
  // opened after the enqueue response, so a fast worker may publish all of its
  // frames before the subscriber registers. A 500ms poll always catches up.
  useEffect(() => {
    if (!running || !activeJobId) return;
    let cancelled = false;
    const poll = async () => {
      try {
        const res = await api.getJob(activeJobId);
        const j = res.job;
        if (cancelled) return;
        setProgress({
          job_id: j.id,
          timeline_id: j.timeline_id,
          tick: j.current_tick,
          target_tick: targetTick || j.current_tick + j.requested_ticks,
          status: j.status,
          error: j.error || undefined,
        });
        if (j.status === 'completed' || j.status === 'failed' || j.status === 'cancelled') {
          streamRef.current?.close();
          streamRef.current = null;
          const terminal: JobProgress = {
            job_id: j.id,
            timeline_id: j.timeline_id,
            tick: j.current_tick,
            target_tick: targetTick || j.current_tick + j.requested_ticks,
            status: j.status,
            error: j.error || undefined,
          };
          setRunning(false);
          setActiveJobId(null);
          // Reload the parent first so timeline heads are current before the
          // terminal progress is rendered, then refresh the job list.
          await onChanged();
          if (cancelled) return;
          setProgress(terminal);
          void loadJobs();
        }
      } catch {
        /* transient polling error */
      }
    };
    void poll();
    const timer = setInterval(() => void poll(), 500);
    return () => {
      cancelled = true;
      clearInterval(timer);
    };
  }, [running, activeJobId, loadJobs, onChanged]);

  const start = async () => {
    setError('');
    setRunning(true);
    setProgress(null);
    try {
      const res = await api.simulate(timeline.id, ticks);
      streamRef.current?.close();
      setActiveJobId(res.job.id);
      setTargetTick(res.job.current_tick + ticks);
      streamRef.current = openJobStream(
        res.job.id,
        (ev) => {
          if (ev.job_id === res.job.id) {
            setProgress(ev);
          }
        },
        () => {
          /* polling performs terminal handling */
        },
      );
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Simulation failed');
      setRunning(false);
      setActiveJobId(null);
    }
  };

  const cancel = async () => {
    if (!progress) return;
    try {
      streamRef.current?.close();
      streamRef.current = null;
      await api.cancelJob(progress.job_id);
      setRunning(false);
      setActiveJobId(null);
      await loadJobs();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Cancel failed');
    }
  };

  return (
    <div className="card flex flex-col gap-3">
      <h2 className="text-base font-semibold text-slate-900 dark:text-white">Simulation control</h2>
      <div className="flex flex-wrap items-end gap-2">
        <div>
          <label className="label" htmlFor="sim-ticks">Ticks (max {timeline.config?.settings.max_ticks_per_job ?? 1000})</label>
          <input
            id="sim-ticks"
            type="number"
            className="input w-28 font-mono"
            min={1}
            max={Math.min(1000, timeline.config?.settings.max_ticks_per_job ?? 1000)}
            value={ticks}
            disabled={readOnly || running}
            onChange={(e) => setTicks(Math.max(1, Math.min(1000, Number(e.target.value) || 1)))}
          />
        </div>
        {!readOnly ? (
          <button className="btn-primary" onClick={() => void start()} disabled={running || timeline.status !== 'active'}>
            {running ? 'Simulating…' : 'Run simulation'}
          </button>
        ) : null}
        {!readOnly && running ? (
          <button className="btn-danger" onClick={() => void cancel()}>Cancel</button>
        ) : null}
      </div>
      {timeline.status !== 'active' ? (
        <p className="text-xs text-amber-600 dark:text-amber-400">This timeline is archived; restore it to run simulations.</p>
      ) : null}
      {progress ? (
        <div className="flex flex-col gap-1">
          <div className="flex justify-between text-xs text-slate-500 dark:text-slate-400">
            <span>Job {progress.job_id.slice(0, 8)} · {progress.status}</span>
            <span>tick {progress.tick}/{progress.target_tick}</span>
          </div>
          <ProgressBar value={progress.tick} max={Math.max(1, progress.target_tick)} />
          {progress.error ? <p className="text-xs text-rose-600 dark:text-rose-400">{progress.error}</p> : null}
        </div>
      ) : null}
      {error ? <ErrorState message={error} /> : null}
      <div className="flex flex-col gap-1">
        <h3 className="text-xs font-semibold uppercase tracking-wide text-slate-500 dark:text-slate-400">Recent jobs</h3>
        {!jobs ? <Spinner label="Loading jobs" /> : jobs.length === 0 ? <p className="text-xs text-slate-500">No jobs yet.</p> : null}
        {jobs?.slice(0, 5).map((j) => (
          <div key={j.id} className="flex items-center justify-between text-xs">
            <span className="font-mono text-slate-500 dark:text-slate-400">{j.id.slice(0, 8)}</span>
            <span>tick {j.current_tick}</span>
            <Badge tone={j.status === 'completed' ? 'green' : j.status === 'failed' ? 'red' : j.status === 'cancelled' ? 'amber' : 'blue'}>{j.status}</Badge>
          </div>
        ))}
      </div>
    </div>
  );
}

function SnapshotInspector({ timeline }: { timeline: Timeline }) {
  const [list, setList] = useState<SnapshotInfo[] | null>(null);
  const [tick, setTick] = useState(timeline.current_tick);
  const [snapshot, setSnapshot] = useState<Snapshot | null>(null);
  const [error, setError] = useState('');
  const [replayFrom, setReplayFrom] = useState(0);
  const [replayTo, setReplayTo] = useState(timeline.current_tick);
  const [replayHash, setReplayHash] = useState('');
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    setSnapshot(null);
    setTick(timeline.current_tick);
    setReplayTo(timeline.current_tick);
    api
      .listSnapshots(timeline.id)
      .then((res) => setList(res.snapshots))
      .catch(() => setList([]));
  }, [timeline.id, timeline.current_tick]);

  const loadSnapshot = useCallback(async () => {
    setError('');
    try {
      const snap = await api.getSnapshot(timeline.id, tick);
      setSnapshot(snap);
    } catch (err) {
      setSnapshot(null);
      setError(err instanceof ApiError ? err.message : 'Snapshot unavailable');
    }
  }, [timeline.id, tick]);

  useEffect(() => {
    void loadSnapshot();
  }, [loadSnapshot]);

  const replay = async () => {
    setBusy(true);
    setError('');
    try {
      const res = await api.replay(timeline.id, replayFrom, replayTo);
      setReplayHash(res.state_hash);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Replay failed');
    } finally {
      setBusy(false);
    }
  };

  const factionNames = useMemo(() => {
    const map: Record<string, string> = {};
    timeline.config?.factions?.forEach((f) => {
      map[f.id] = f.name || f.id;
    });
    return map;
  }, [timeline.config]);

  return (
    <div className="card flex flex-col gap-3">
      <h2 className="text-base font-semibold text-slate-900 dark:text-white">Historical inspector</h2>
      <div className="flex flex-wrap items-end gap-2">
        <div>
          <label className="label" htmlFor="snap-tick">Tick</label>
          <input
            id="snap-tick"
            type="number"
            className="input w-28 font-mono"
            min={0}
            max={timeline.current_tick}
            value={tick}
            onChange={(e) => setTick(Math.max(0, Math.min(timeline.current_tick, Number(e.target.value))))}
          />
        </div>
        {list && list.length > 0 ? (
          <input
            type="range"
            className="min-w-[160px] flex-1 accent-accent-500"
            min={0}
            max={timeline.current_tick}
            value={tick}
            onChange={(e) => setTick(Number(e.target.value))}
            aria-label="Snapshot tick"
          />
        ) : null}
        <Badge tone={snapshot?.verified ? 'green' : 'slate'}>{snapshot?.verified ? 'hash verified' : 'unverified'}</Badge>
      </div>
      {!list ? <Spinner label="Loading snapshots" /> : null}
      {error ? <ErrorState message={error} /> : null}
      {snapshot ? (
        <>
          <div className="overflow-x-auto">
            <table className="w-full min-w-[520px] border-collapse">
              <thead>
                <tr className="border-b border-slate-200 dark:border-ink-800">
                  <th className="th">Faction</th>
                  <th className="th">Pop</th>
                  <th className="th">Food</th>
                  <th className="th">Energy</th>
                  <th className="th">Materials</th>
                  <th className="th">Tech</th>
                  <th className="th">Stab</th>
                </tr>
              </thead>
              <tbody>
                {(snapshot.state.factions ?? []).map((f) => (
                  <tr key={f.id} className="border-b border-slate-100 dark:border-ink-800/60">
                    <td className="td font-medium">{factionNames[f.id] ?? f.id}</td>
                    <td className="td font-mono text-xs">{f.state.population}</td>
                    <td className="td font-mono text-xs">{f.state.food}</td>
                    <td className="td font-mono text-xs">{f.state.energy}</td>
                    <td className="td font-mono text-xs">{f.state.materials}</td>
                    <td className="td font-mono text-xs">{f.state.technology}</td>
                    <td className="td font-mono text-xs">{f.state.stability}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          {(snapshot.state.relationships?.length ?? 0) > 0 ? (
            <div className="text-xs text-slate-500 dark:text-slate-400">
              Relationships:{' '}
              {(snapshot.state.relationships ?? []).map((r) => (
                <span key={`${r.source_id}-${r.target_id}`} className="mr-2 font-mono">
                  {r.source_id}→{r.target_id}: {r.score}
                </span>
              ))}
            </div>
          ) : null}
          <p className="break-all font-mono text-[11px] text-slate-500 dark:text-slate-400">SHA-256 {snapshot.state_hash}</p>
        </>
      ) : null}

      <div className="mt-2 flex flex-wrap items-end gap-2 border-t border-slate-200 pt-3 dark:border-ink-800">
        <div>
          <label className="label">Replay from</label>
          <input type="number" className="input w-24 font-mono" min={0} value={replayFrom} onChange={(e) => setReplayFrom(Math.max(0, Number(e.target.value)))} />
        </div>
        <div>
          <label className="label">to</label>
          <input type="number" className="input w-24 font-mono" min={0} value={replayTo} onChange={(e) => setReplayTo(Math.max(0, Number(e.target.value)))} />
        </div>
        <button className="btn-secondary px-3 py-2 text-xs" onClick={() => void replay()} disabled={busy}>
          Replay
        </button>
        {replayHash ? (
          <p className="text-xs text-slate-500 dark:text-slate-400">
            hash <span className="break-all font-mono">{replayHash.slice(0, 16)}…</span>
            {snapshot && replayHash === snapshot.state_hash ? ' (matches current view)' : ''}
          </p>
        ) : null}
      </div>
    </div>
  );
}

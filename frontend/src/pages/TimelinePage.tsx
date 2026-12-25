import { useCallback, useEffect, useMemo, useRef, useState, type FormEvent } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import {
  CartesianGrid,
  Line,
  LineChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts';
import { api, errorMessage } from '../api/client';
import type {
  EngineState,
  EventEffect,
  Job,
  ReplayResult,
  Rules,
  Snapshot,
  Timeline,
  TimelineEvent,
  UniverseDetail,
} from '../api/types';
import { EventForm } from '../components/EventForm';
import { RuleEditor } from '../components/ConditionEditor';
import { TimelineGraph } from '../components/TimelineGraph';
import { useToast } from '../components/Toast';
import {
  Badge,
  Button,
  Card,
  ConfirmDialog,
  EmptyState,
  ErrorState,
  InlineError,
  InlineSuccess,
  Input,
  LoadingState,
  Modal,
  PageHeader,
  Select,
  Textarea,
} from '../components/ui';
import { formatDateTime, formatNumber, formatSigned } from '../lib/format';

interface ChartPoint {
  tick: number;
  population: number;
  food: number;
  energy: number;
  materials: number;
  technology: number;
  stability: number;
}

const metricOptions: Array<{ key: keyof Omit<ChartPoint, 'tick'>; label: string; color: string }> = [
  { key: 'population', label: 'Population', color: '#6366f1' },
  { key: 'food', label: 'Food', color: '#10b981' },
  { key: 'energy', label: 'Energy', color: '#f59e0b' },
  { key: 'materials', label: 'Materials', color: '#8b5cf6' },
  { key: 'technology', label: 'Technology', color: '#0ea5e9' },
  { key: 'stability', label: 'Stability', color: '#ec4899' },
];

function stateTotals(state: EngineState): Omit<ChartPoint, 'tick'> {
  return state.factions.reduce(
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
}

function effectSummary(effect: EventEffect): string {
  const parts: string[] = [];
  const labels: Array<[keyof Omit<EventEffect, 'relationship_deltas'>, string]> = [
    ['food_delta', 'food'],
    ['energy_delta', 'energy'],
    ['materials_delta', 'materials'],
    ['population_delta', 'population'],
    ['technology_delta', 'technology'],
    ['stability_delta', 'stability'],
  ];
  for (const [key, label] of labels) {
    const v = effect[key];
    if (v) parts.push(`${formatSigned(v)} ${label}`);
  }
  if (effect.relationship_deltas && effect.relationship_deltas.length > 0) {
    for (const rd of effect.relationship_deltas) {
      parts.push(`${rd.source}→${rd.target} ${formatSigned(rd.delta)}`);
    }
  }
  return parts.length > 0 ? parts.join(', ') : 'No effects';
}

function eventStatusTone(status: TimelineEvent['status']): 'success' | 'warning' | 'danger' | 'neutral' | 'info' {
  switch (status) {
    case 'executed':
      return 'success';
    case 'pending':
      return 'info';
    case 'missed':
      return 'danger';
    default:
      return 'neutral';
  }
}

function jobStatusTone(status: Job['status']): 'success' | 'warning' | 'danger' | 'info' | 'neutral' {
  switch (status) {
    case 'completed':
      return 'success';
    case 'running':
    case 'queued':
      return 'info';
    case 'failed':
    case 'interrupted':
      return 'danger';
    case 'cancelled':
      return 'warning';
    default:
      return 'neutral';
  }
}

function isTerminal(status: Job['status']): boolean {
  return status === 'completed' || status === 'cancelled' || status === 'failed' || status === 'interrupted';
}

export function TimelinePage() {
  const { id } = useParams<{ id: string }>();
  const navigate = useNavigate();
  const { notify } = useToast();

  const [timeline, setTimeline] = useState<Timeline | null>(null);
  const [detail, setDetail] = useState<UniverseDetail | null>(null);
  const [events, setEvents] = useState<TimelineEvent[]>([]);
  const [chartSnapshots, setChartSnapshots] = useState<Snapshot[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const [ticksInput, setTicksInput] = useState(1);
  const [activeJob, setActiveJob] = useState<Job | null>(null);
  const [running, setRunning] = useState(false);
  const esRef = useRef<EventSource | null>(null);
  const pollRef = useRef<number | null>(null);
  const doneJobRef = useRef<string | null>(null);

  const [replayResult, setReplayResult] = useState<ReplayResult | null>(null);
  const [replayError, setReplayError] = useState<string | null>(null);
  const [replaying, setReplaying] = useState(false);

  const [inspectedTick, setInspectedTick] = useState(0);
  const [inspectedSnapshot, setInspectedSnapshot] = useState<(Snapshot & { state: EngineState }) | null>(null);
  const [inspectLoading, setInspectLoading] = useState(false);
  const [inspectError, setInspectError] = useState<string | null>(null);
  const [rawJson, setRawJson] = useState(false);

  const [chartMetric, setChartMetric] = useState<keyof Omit<ChartPoint, 'tick'>>('population');

  const [eventModalOpen, setEventModalOpen] = useState(false);
  const [deleteEventTarget, setDeleteEventTarget] = useState<TimelineEvent | null>(null);

  const [renameOpen, setRenameOpen] = useState(false);
  const [renameName, setRenameName] = useState('');
  const [renameDescription, setRenameDescription] = useState('');
  const [renameError, setRenameError] = useState<string | null>(null);

  const [forkOpen, setForkOpen] = useState(false);
  const [forkName, setForkName] = useState('');
  const [forkDescription, setForkDescription] = useState('');
  const [forkTick, setForkTick] = useState(0);
  const [forkError, setForkError] = useState<string | null>(null);
  const [forkBusy, setForkBusy] = useState(false);

  const [rulesOpen, setRulesOpen] = useState(false);
  const [rulesDraft, setRulesDraft] = useState<Rules | null>(null);
  const [rulesError, setRulesError] = useState<string | null>(null);
  const [rulesSaving, setRulesSaving] = useState(false);

  const [archiveBusy, setArchiveBusy] = useState(false);
  const [deleteTimelineOpen, setDeleteTimelineOpen] = useState(false);
  const [deleteTimelineBusy, setDeleteTimelineBusy] = useState(false);

  const loadAll = useCallback(async () => {
    if (!id) return;
    setLoading(true);
    setError(null);
    try {
      const tl = await api.timelines.get(id);
      const [uniDetail, evs, snaps] = await Promise.all([
        api.universes.get(tl.universe_id),
        api.timelines.events(id),
        api.timelines.snapshots(id, { from: 0, to: tl.current_tick, includeState: true }),
      ]);
      setTimeline(tl);
      setDetail(uniDetail);
      setEvents(evs);
      setChartSnapshots(snaps.snapshots);
      setInspectedTick((prev) => (prev > tl.current_tick ? tl.current_tick : prev));
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setLoading(false);
    }
  }, [id]);

  useEffect(() => {
    setTimeline(null);
    setDetail(null);
    setReplayResult(null);
    setActiveJob(null);
    setRunning(false);
    setInspectedTick(0);
    setInspectedSnapshot(null);
    void loadAll();
  }, [id, loadAll]);

  useEffect(() => {
    return () => {
      esRef.current?.close();
      if (pollRef.current !== null) window.clearInterval(pollRef.current);
    };
  }, []);

  // Load inspected snapshot state whenever the selected tick or timeline changes.
  useEffect(() => {
    if (!timeline || !id) return;
    let cancelled = false;
    setInspectLoading(true);
    setInspectError(null);
    api.timelines
      .snapshot(id, inspectedTick)
      .then((snap) => {
        if (!cancelled) setInspectedSnapshot(snap);
      })
      .catch((err) => {
        if (!cancelled) setInspectError(errorMessage(err));
      })
      .finally(() => {
        if (!cancelled) setInspectLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [id, timeline, inspectedTick]);

  const finishJob = useCallback(
    (job: Job) => {
      if (doneJobRef.current === job.id) return;
      doneJobRef.current = job.id;
      esRef.current?.close();
      esRef.current = null;
      if (pollRef.current !== null) {
        window.clearInterval(pollRef.current);
        pollRef.current = null;
      }
      setActiveJob(job);
      setRunning(false);
      if (job.status === 'completed') {
        notify(`Simulation advanced ${job.ticks_completed} tick${job.ticks_completed === 1 ? '' : 's'}`, 'success');
      } else if (job.status === 'cancelled') {
        notify(`Simulation cancelled after ${job.ticks_completed} committed tick(s)`, 'info');
      } else {
        notify(job.error_message || `Simulation ${job.status}`, 'error');
      }
      void loadAll();
    },
    [loadAll, notify],
  );

  const updateJob = useCallback(
    (job: Job) => {
      setActiveJob(job);
      if (isTerminal(job.status)) finishJob(job);
    },
    [finishJob],
  );

  const startWatching = useCallback(
    (job: Job) => {
      doneJobRef.current = null;
      setActiveJob(job);
      setRunning(true);
      esRef.current?.close();
      if (pollRef.current !== null) window.clearInterval(pollRef.current);

      const es = new EventSource(api.jobs.streamUrl(job.id));
      esRef.current = es;
      const onEvent = (ev: MessageEvent) => {
        try {
          updateJob(JSON.parse(ev.data) as Job);
        } catch {
          /* ignore malformed event */
        }
      };
      es.addEventListener('progress', onEvent as EventListener);
      es.addEventListener('done', onEvent as EventListener);

      pollRef.current = window.setInterval(() => {
        void api.jobs
          .get(job.id)
          .then((j) => updateJob(j))
          .catch(() => undefined);
      }, 750);
    },
    [updateJob],
  );

  const startSimulation = async (ticks: number) => {
    if (!timeline) return;
    if (!Number.isInteger(ticks) || ticks < 1 || ticks > 1000) {
      notify('Ticks must be an integer between 1 and 1000.', 'error');
      return;
    }
    try {
      setReplayResult(null);
      setReplayError(null);
      const res = await api.timelines.simulate(timeline.id, ticks, false);
      startWatching(res.job);
    } catch (err) {
      notify(errorMessage(err), 'error');
    }
  };

  const cancelJob = async () => {
    if (!activeJob) return;
    try {
      const job = await api.jobs.cancel(activeJob.id);
      updateJob(job);
    } catch (err) {
      notify(errorMessage(err), 'error');
    }
  };

  const verifyReplay = async () => {
    if (!timeline) return;
    setReplaying(true);
    setReplayError(null);
    setReplayResult(null);
    try {
      const res = await api.timelines.replay(timeline.id);
      setReplayResult(res);
    } catch (err) {
      setReplayError(errorMessage(err));
    } finally {
      setReplaying(false);
    }
  };

  const toggleEvent = async (ev: TimelineEvent) => {
    if (!timeline) return;
    try {
      await api.timelines.updateEvent(timeline.id, ev.id, { enabled: !ev.enabled });
      notify(ev.enabled ? 'Event disabled' : 'Event enabled', 'success');
      setEvents(await api.timelines.events(timeline.id));
    } catch (err) {
      notify(errorMessage(err), 'error');
    }
  };

  const confirmDeleteEvent = async () => {
    if (!timeline || !deleteEventTarget) return;
    try {
      await api.timelines.deleteEvent(timeline.id, deleteEventTarget.id);
      notify('Event deleted', 'success');
      setDeleteEventTarget(null);
      setEvents(await api.timelines.events(timeline.id));
    } catch (err) {
      notify(errorMessage(err), 'error');
      setDeleteEventTarget(null);
    }
  };

  const openRename = () => {
    if (!timeline) return;
    setRenameName(timeline.name);
    setRenameDescription(timeline.description);
    setRenameError(null);
    setRenameOpen(true);
  };

  const saveRename = async (e?: FormEvent) => {
    e?.preventDefault();
    if (!timeline) return;
    if (!renameName.trim()) {
      setRenameError('Name is required.');
      return;
    }
    try {
      await api.timelines.patch(timeline.id, { name: renameName.trim(), description: renameDescription });
      notify('Timeline updated', 'success');
      setRenameOpen(false);
      await loadAll();
    } catch (err) {
      setRenameError(errorMessage(err));
    }
  };

  const openFork = () => {
    if (!timeline) return;
    setForkName(`${timeline.name} branch`);
    setForkDescription('');
    setForkTick(timeline.current_tick);
    setForkError(null);
    setForkOpen(true);
  };

  const submitFork = async (e?: FormEvent) => {
    e?.preventDefault();
    if (!timeline) return;
    if (!forkName.trim()) {
      setForkError('Branch name is required.');
      return;
    }
    setForkBusy(true);
    setForkError(null);
    try {
      const created = await api.timelines.fork(timeline.id, {
        name: forkName.trim(),
        description: forkDescription,
        fork_tick: forkTick,
      });
      notify(`Created branch "${created.name}"`, 'success');
      setForkOpen(false);
      navigate(`/timelines/${created.id}`);
    } catch (err) {
      setForkError(errorMessage(err));
    } finally {
      setForkBusy(false);
    }
  };

  const toggleArchive = async () => {
    if (!timeline) return;
    setArchiveBusy(true);
    try {
      await api.timelines.patch(timeline.id, { archived: timeline.status !== 'archived' });
      notify(timeline.status === 'archived' ? 'Timeline restored' : 'Timeline archived', 'success');
      await loadAll();
    } catch (err) {
      notify(errorMessage(err), 'error');
    } finally {
      setArchiveBusy(false);
    }
  };

  const confirmDeleteTimeline = async () => {
    if (!timeline) return;
    setDeleteTimelineBusy(true);
    try {
      await api.timelines.delete(timeline.id);
      notify(`Deleted timeline "${timeline.name}"`, 'success');
      navigate(`/universes/${timeline.universe_id}`);
    } catch (err) {
      notify(errorMessage(err), 'error');
      setDeleteTimelineBusy(false);
      setDeleteTimelineOpen(false);
    }
  };

  const openRules = () => {
    if (!timeline) return;
    setRulesDraft(timeline.config);
    setRulesError(null);
    setRulesOpen(true);
  };

  const saveRules = async () => {
    if (!timeline || !rulesDraft) return;
    setRulesSaving(true);
    setRulesError(null);
    try {
      await api.timelines.patch(timeline.id, { config: rulesDraft });
      notify('Timeline rules saved', 'success');
      setRulesOpen(false);
      await loadAll();
    } catch (err) {
      setRulesError(errorMessage(err));
    } finally {
      setRulesSaving(false);
    }
  };

  const chartData = useMemo<ChartPoint[]>(() => {
    return chartSnapshots
      .filter((s) => s.state)
      .map((s) => ({ tick: s.tick, ...stateTotals(s.state as EngineState) }));
  }, [chartSnapshots]);

  if (loading && !timeline) return <LoadingState label="Loading timeline…" />;
  if (error && !timeline) return <ErrorState message={error} onRetry={() => void loadAll()} />;
  if (!timeline || !detail) return null;

  const { universe, factions, timelines } = detail;
  const factionIds = factions.map((f) => f.stable_id);
  const archived = timeline.status === 'archived' || universe.archived_at !== null;
  const canEditRules = timeline.current_tick === timeline.base_tick && !archived && !running;
  const parent = timeline.parent_timeline_id ? timelines.find((t) => t.id === timeline.parent_timeline_id) : null;
  const otherTimelines = timelines.filter((t) => t.id !== timeline.id);
  const compareIds = otherTimelines[0] ? [timeline.id, otherTimelines[0].id] : [timeline.id];
  const compareHref = `/compare?universe=${universe.id}&timelines=${compareIds.join(',')}`;
  const activeMetric = metricOptions.find((m) => m.key === chartMetric) ?? metricOptions[0]!;
  const progressPct = activeJob
    ? Math.min(100, Math.round((activeJob.ticks_completed / Math.max(1, activeJob.ticks_requested)) * 100))
    : 0;

  return (
    <div className="space-y-6">
      <PageHeader
        eyebrow={
          <Link to={`/universes/${universe.id}`} className="hover:underline">
            ← {universe.name}
          </Link>
        }
        title={
          <span className="inline-flex flex-wrap items-center gap-2">
            {timeline.name}
            <Badge tone="info">tick {timeline.current_tick}</Badge>
            {parent && <Badge tone="purple">fork of {parent.name} @ {timeline.fork_tick}</Badge>}
            {timeline.parent_timeline_id === null && <Badge>root</Badge>}
            {timeline.status === 'archived' && <Badge tone="warning">Archived</Badge>}
          </span>
        }
        description={timeline.description || 'Independent deterministic history.'}
        actions={
          <>
            <Link to={compareHref}>
              <Button size="sm" variant="outline">Compare</Button>
            </Link>
            <Button size="sm" variant="outline" onClick={openRename}>Rename</Button>
            <Button size="sm" variant="outline" onClick={openRules} disabled={!canEditRules} title={canEditRules ? 'Edit timeline rules' : 'Rules can only be edited before advancing beyond the base tick'}>
              Edit rules
            </Button>
            <Button size="sm" variant="outline" onClick={openFork} disabled={archived}>Fork</Button>
            <Button size="sm" variant="outline" onClick={() => void toggleArchive()} loading={archiveBusy}>
              {timeline.status === 'archived' ? 'Restore' : 'Archive'}
            </Button>
            {timeline.parent_timeline_id !== null && (
              <Button size="sm" variant="ghost" className="text-rose-600 dark:text-rose-400" onClick={() => setDeleteTimelineOpen(true)} disabled={running}>
                Delete
              </Button>
            )}
          </>
        }
      />

      {universe.archived_at && (
        <div className="rounded-lg border border-amber-200 bg-amber-50 px-4 py-3 text-sm text-amber-800 dark:border-amber-900 dark:bg-amber-950/40 dark:text-amber-200">
          The parent universe is archived. Restore the universe to simulate or modify this timeline.
        </div>
      )}
      {timeline.status === 'archived' && (
        <div className="rounded-lg border border-slate-200 bg-slate-100 px-4 py-3 text-sm text-slate-700 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-300">
          This timeline is archived. Restore it to simulate, fork, or edit events.
        </div>
      )}

      <div className="grid gap-5 lg:grid-cols-[minmax(0,1fr)_360px]">
        <Card className="space-y-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <h2 className="text-base font-semibold">Timeline graph</h2>
              <p className="text-xs text-slate-500 dark:text-slate-400">Click any timeline node to open its workspace.</p>
            </div>
            <Link to={`/universes/${universe.id}`} className="text-xs font-medium text-brand-600 hover:underline dark:text-brand-400">
              Manage branches
            </Link>
          </div>
          <TimelineGraph
            timelines={timelines}
            currentTimelineId={timeline.id}
            height={260}
            onSelect={(timelineId) => {
              if (timelineId !== timeline.id) navigate(`/timelines/${timelineId}`);
            }}
          />
        </Card>

        <Card className="space-y-4">
          <div>
            <h2 className="text-base font-semibold">Simulation control</h2>
            <p className="text-xs text-slate-500 dark:text-slate-400">
              Committed tick <span className="font-mono">{timeline.current_tick}</span> · deterministic, transactional per tick.
            </p>
          </div>
          <div className="flex flex-wrap items-end gap-2">
            <Input
              label="Ticks to advance"
              type="number"
              min={1}
              max={1000}
              value={ticksInput}
              disabled={archived || running}
              onChange={(e) => setTicksInput(Number(e.target.value) || 1)}
              containerClassName="w-32"
            />
            <Button onClick={() => void startSimulation(1)} disabled={archived || running}>
              +1 tick
            </Button>
            <Button variant="outline" onClick={() => void startSimulation(ticksInput)} disabled={archived || running}>
              Advance {ticksInput}
            </Button>
          </div>
          {running && activeJob && (
            <Button variant="danger" size="sm" onClick={() => void cancelJob()}>
              Cancel simulation
            </Button>
          )}
          <div className="border-t pt-3">
            <Button variant="outline" size="sm" onClick={() => void verifyReplay()} loading={replaying} disabled={running}>
              Verify deterministic replay
            </Button>
            {replayError && <div className="mt-2"><InlineError message={replayError} /></div>}
            {replayResult && (
              <div className="mt-2 space-y-1">
                {replayResult.matches ? (
                  <InlineSuccess
                    message={`Replay verified: ${replayResult.checked_ticks} tick(s) from tick ${replayResult.from_tick} to ${replayResult.to_tick} match canonical SHA-256 hashes.`}
                  />
                ) : (
                  <InlineError
                    message={`Replay mismatch on ${replayResult.mismatches.length} tick(s): ${replayResult.mismatches
                      .slice(0, 3)
                      .map((m) => `tick ${m.tick}`)
                      .join(', ')}`}
                  />
                )}
              </div>
            )}
          </div>
          {activeJob && (
            <div className="space-y-2 rounded-lg border p-3" aria-live="polite">
              <div className="flex items-center justify-between gap-2">
                <span className="text-xs font-semibold uppercase tracking-wide text-slate-400">Simulation job</span>
                <Badge tone={jobStatusTone(activeJob.status)}>{activeJob.status}</Badge>
              </div>
              <div className="h-2 w-full overflow-hidden rounded-full bg-slate-200 dark:bg-slate-800">
                <div
                  className={`h-full rounded-full transition-all ${activeJob.status === 'failed' || activeJob.status === 'interrupted' ? 'bg-rose-500' : activeJob.status === 'cancelled' ? 'bg-amber-500' : 'bg-brand-500'}`}
                  style={{ width: `${progressPct}%` }}
                />
              </div>
              <div className="flex justify-between text-xs text-slate-500 dark:text-slate-400">
                <span>
                  {activeJob.ticks_completed} / {activeJob.ticks_requested} committed
                </span>
                <span>
                  ticks {activeJob.start_tick} → {activeJob.end_tick}
                </span>
              </div>
              {activeJob.error_message && <p className="text-xs text-rose-600 dark:text-rose-400">{activeJob.error_message}</p>}
              {activeJob.cancel_requested && !isTerminal(activeJob.status) && (
                <p className="text-xs text-amber-600 dark:text-amber-400">Cancellation requested — stopping after the current committed tick.</p>
              )}
            </div>
          )}
        </Card>
      </div>

      <div className="grid gap-5 xl:grid-cols-2">
        <Card className="space-y-4">
          <div>
            <h2 className="text-base font-semibold">Historical state inspector</h2>
            <p className="text-xs text-slate-500 dark:text-slate-400">
              Inspect any committed tick. Snapshots are immutable and content-hashed.
            </p>
          </div>
          <div className="flex flex-wrap items-end gap-2">
            <Button
              size="sm"
              variant="outline"
              onClick={() => setInspectedTick((t) => Math.max(0, t - 1))}
              disabled={inspectedTick <= 0}
            >
              ← Prev
            </Button>
            <Input
              label="Tick"
              type="number"
              min={0}
              max={timeline.current_tick}
              value={inspectedTick}
              onChange={(e) => setInspectedTick(Math.max(0, Math.min(timeline.current_tick, Number(e.target.value) || 0)))}
              containerClassName="w-24"
            />
            <Button
              size="sm"
              variant="outline"
              onClick={() => setInspectedTick((t) => Math.min(timeline.current_tick, t + 1))}
              disabled={inspectedTick >= timeline.current_tick}
            >
              Next →
            </Button>
            <Button size="sm" variant="primary" onClick={() => setInspectedTick(timeline.current_tick)}>
              Latest
            </Button>
            <div className="flex-1 min-w-[120px] pb-2">
              <input
                type="range"
                aria-label="Snapshot tick slider"
                min={0}
                max={timeline.current_tick}
                value={inspectedTick}
                onChange={(e) => setInspectedTick(Number(e.target.value))}
                className="w-full accent-brand-600"
              />
            </div>
          </div>

          {inspectError && <InlineError message={inspectError} />}
          {inspectLoading && !inspectedSnapshot && <LoadingState label="Loading snapshot…" />}
          {inspectedSnapshot && (
            <div className="space-y-3">
              <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
                <span className="text-slate-500 dark:text-slate-400">
                  Tick <span className="font-mono font-semibold text-slate-800 dark:text-slate-100">{inspectedSnapshot.tick}</span> · committed{' '}
                  {formatDateTime(inspectedSnapshot.created_at)}
                </span>
                <button
                  type="button"
                  className="font-medium text-brand-600 hover:underline dark:text-brand-400"
                  onClick={() => setRawJson((v) => !v)}
                >
                  {rawJson ? 'Show table' : 'Show raw JSON'}
                </button>
              </div>
              <div className="rounded-lg bg-slate-50 px-3 py-2 font-mono text-[11px] break-all text-slate-600 dark:bg-slate-950 dark:text-slate-300">
                SHA-256 {inspectedSnapshot.state_hash}
              </div>
              {rawJson ? (
                <pre className="max-h-72 overflow-auto rounded-lg border bg-slate-950 p-3 text-xs text-slate-100">
                  {JSON.stringify(inspectedSnapshot.state, null, 2)}
                </pre>
              ) : (
                <>
                  <div className="overflow-x-auto rounded-lg border">
                    <table className="w-full text-left text-xs">
                      <thead className="bg-slate-50 text-[11px] uppercase tracking-wide text-slate-400 dark:bg-slate-800/60">
                        <tr>
                          <th className="px-2.5 py-2">Faction</th>
                          <th className="px-2.5 py-2">Pop</th>
                          <th className="px-2.5 py-2">Food</th>
                          <th className="px-2.5 py-2">Energy</th>
                          <th className="px-2.5 py-2">Materials</th>
                          <th className="px-2.5 py-2">Tech</th>
                          <th className="px-2.5 py-2">Stability</th>
                        </tr>
                      </thead>
                      <tbody>
                        {inspectedSnapshot.state.factions.map((f) => (
                          <tr key={f.id} className="border-t">
                            <td className="px-2.5 py-2 font-medium">
                              {f.name} <span className="text-slate-400">({f.id})</span>
                            </td>
                            <td className="px-2.5 py-2 font-mono">{formatNumber(f.population)}</td>
                            <td className="px-2.5 py-2 font-mono">{formatNumber(f.food)}</td>
                            <td className="px-2.5 py-2 font-mono">{formatNumber(f.energy)}</td>
                            <td className="px-2.5 py-2 font-mono">{formatNumber(f.materials)}</td>
                            <td className="px-2.5 py-2 font-mono">{f.technology}</td>
                            <td className="px-2.5 py-2 font-mono">{f.stability}</td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                  {inspectedSnapshot.state.relationships.length > 0 && (
                    <div className="flex flex-wrap gap-2">
                      {inspectedSnapshot.state.relationships.map((r) => (
                        <Badge key={`${r.source}-${r.target}`} tone={r.status === 'cooperation' ? 'success' : r.status === 'hostility' ? 'danger' : 'neutral'}>
                          {r.source} → {r.target}: {formatSigned(r.score)} ({r.status})
                        </Badge>
                      ))}
                    </div>
                  )}
                </>
              )}
            </div>
          )}
        </Card>

        <Card className="space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <h2 className="text-base font-semibold">Historical trends</h2>
              <p className="text-xs text-slate-500 dark:text-slate-400">Aggregate metrics across all factions from tick 0 to {timeline.current_tick}.</p>
            </div>
            <Select aria-label="Chart metric" value={chartMetric} onChange={(e) => setChartMetric(e.target.value as keyof Omit<ChartPoint, 'tick'>)} containerClassName="w-36">
              {metricOptions.map((m) => (
                <option key={m.key} value={m.key}>
                  {m.label}
                </option>
              ))}
            </Select>
          </div>
          {chartData.length <= 1 ? (
            <div className="flex h-[240px] items-center justify-center rounded-lg border border-dashed text-sm text-slate-500 dark:text-slate-400">
              Advance the simulation to see historical trends.
            </div>
          ) : (
            <div className="h-[240px] w-full">
              <ResponsiveContainer width="100%" height="100%">
                <LineChart data={chartData} margin={{ top: 8, right: 16, left: 0, bottom: 0 }}>
                  <CartesianGrid strokeDasharray="3 3" stroke="currentColor" className="text-slate-200 dark:text-slate-800" />
                  <XAxis dataKey="tick" tick={{ fontSize: 11 }} stroke="currentColor" className="text-slate-400" />
                  <YAxis tick={{ fontSize: 11 }} width={64} stroke="currentColor" className="text-slate-400" />
                  <Tooltip
                    contentStyle={{ fontSize: 12, borderRadius: 8, border: '1px solid #cbd5e1', background: 'var(--tooltip-bg, #ffffff)', color: 'var(--tooltip-fg, #0f172a)' }}
                    formatter={(value: number) => [formatNumber(value), activeMetric.label]}
                    labelFormatter={(tick) => `Tick ${tick}`}
                  />
                  <Line type="monotone" dataKey={activeMetric.key} name={activeMetric.label} stroke={activeMetric.color} strokeWidth={2} dot={chartData.length < 25} />
                </LineChart>
              </ResponsiveContainer>
            </div>
          )}
        </Card>
      </div>

      <Card className="space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h2 className="text-base font-semibold">Events</h2>
            <p className="text-xs text-slate-500 dark:text-slate-400">
              Scheduled and conditional events attached to this timeline. Events added now become effective from the next tick.
            </p>
          </div>
          <Button size="sm" onClick={() => setEventModalOpen(true)} disabled={archived || running}>
            + Add event
          </Button>
        </div>
        {events.length === 0 ? (
          <EmptyState
            title="No events on this timeline"
            description="Add a scheduled event for a specific tick or a conditional event that triggers when a predicate becomes true."
          />
        ) : (
          <div className="space-y-2">
            {events.map((ev) => (
              <div key={ev.id} className="rounded-lg border p-3">
                <div className="flex flex-wrap items-start justify-between gap-2">
                  <div className="min-w-0">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="font-semibold">{ev.name}</span>
                      <Badge tone="info">{ev.id}</Badge>
                      <Badge tone={ev.trigger_type === 'scheduled' ? 'purple' : 'neutral'}>{ev.trigger_type}</Badge>
                      <Badge tone={eventStatusTone(ev.status)}>{ev.status}</Badge>
                    </div>
                    <p className="mt-1 text-xs text-slate-500 dark:text-slate-400">
                      {ev.trigger_type === 'scheduled'
                        ? `Tick ${ev.scheduled_tick}${ev.repeat_every ? `, every ${ev.repeat_every} ticks` : ' (one-time)'}`
                        : `Predicate-based ${ev.one_time === false ? 'repeatable' : 'one-time'} event`}
                      {' · '}Target: {ev.target_faction_id || '*'}
                      {' · '}Chance: {(ev.chance_basis_points ?? 10000) / 100}%
                      {' · '}Effects: {effectSummary(ev.effects)}
                    </p>
                    {ev.execution_ticks.length > 0 && (
                      <p className="mt-1 text-xs text-emerald-700 dark:text-emerald-300">
                        Executed at tick{ev.execution_ticks.length > 1 ? 's' : ''}: {ev.execution_ticks.join(', ')}
                      </p>
                    )}
                    {ev.description && <p className="mt-1 text-xs text-slate-500 dark:text-slate-400">{ev.description}</p>}
                  </div>
                  <div className="flex flex-wrap gap-1.5">
                    <Button
                      size="sm"
                      variant="outline"
                      onClick={() => void toggleEvent(ev)}
                      disabled={ev.execution_count > 0 || archived || running}
                      title={ev.execution_count > 0 ? 'Executed events keep their enabled state to preserve replay history' : undefined}
                    >
                      {ev.enabled ? 'Disable' : 'Enable'}
                    </Button>
                    <Button
                      size="sm"
                      variant="ghost"
                      className="text-rose-600 dark:text-rose-400"
                      onClick={() => setDeleteEventTarget(ev)}
                      disabled={ev.execution_count > 0 || archived || running}
                    >
                      Delete
                    </Button>
                  </div>
                </div>
              </div>
            ))}
          </div>
        )}
      </Card>

      <Card className="space-y-3">
        <h2 className="text-base font-semibold">Timeline details</h2>
        <dl className="grid gap-3 text-sm sm:grid-cols-2 lg:grid-cols-4">
          <div>
            <dt className="text-xs uppercase tracking-wide text-slate-400">Fork tick</dt>
            <dd className="mt-0.5 font-mono">{timeline.fork_tick}</dd>
          </div>
          <div>
            <dt className="text-xs uppercase tracking-wide text-slate-400">Base tick</dt>
            <dd className="mt-0.5 font-mono">{timeline.base_tick}</dd>
          </div>
          <div>
            <dt className="text-xs uppercase tracking-wide text-slate-400">Current tick</dt>
            <dd className="mt-0.5 font-mono">{timeline.current_tick}</dd>
          </div>
          <div>
            <dt className="text-xs uppercase tracking-wide text-slate-400">Created</dt>
            <dd className="mt-0.5">{formatDateTime(timeline.created_at)}</dd>
          </div>
        </dl>
        <details className="rounded-lg border p-3">
          <summary className="cursor-pointer text-sm font-medium">Simulation configuration (JSON)</summary>
          <pre className="mt-2 max-h-64 overflow-auto text-xs">{JSON.stringify(timeline.config, null, 2)}</pre>
        </details>
      </Card>

      {/* Modals */}
      <Modal open={eventModalOpen} title="Add event" onClose={() => setEventModalOpen(false)} size="xl">
        <EventForm
          factionIds={factionIds}
          currentTick={timeline.current_tick}
          submitLabel="Create event"
          onCancel={() => setEventModalOpen(false)}
          onSubmit={async (payload) => {
            await api.timelines.createEvent(timeline.id, payload);
            notify('Event created', 'success');
            setEventModalOpen(false);
            setEvents(await api.timelines.events(timeline.id));
          }}
        />
      </Modal>

      <ConfirmDialog
        open={deleteEventTarget !== null}
        title="Delete event?"
        message={`Delete event "${deleteEventTarget?.name ?? ''}" (${deleteEventTarget?.id ?? ''})?`}
        confirmLabel="Delete event"
        onConfirm={() => void confirmDeleteEvent()}
        onCancel={() => setDeleteEventTarget(null)}
      />

      <Modal
        open={renameOpen}
        title="Rename timeline"
        onClose={() => setRenameOpen(false)}
        footer={
          <>
            <Button variant="outline" onClick={() => setRenameOpen(false)}>Cancel</Button>
            <Button onClick={() => void saveRename()}>Save</Button>
          </>
        }
      >
        <form onSubmit={(e) => void saveRename(e)} className="space-y-4">
          <InlineError message={renameError} />
          <Input label="Name" value={renameName} onChange={(e) => setRenameName(e.target.value)} required />
          <Textarea label="Description" value={renameDescription} onChange={(e) => setRenameDescription(e.target.value)} />
        </form>
      </Modal>

      <Modal
        open={forkOpen}
        title="Fork timeline"
        description={`Create an independent branch from "${timeline.name}" at a committed tick (0–${timeline.current_tick}).`}
        onClose={() => setForkOpen(false)}
        footer={
          <>
            <Button variant="outline" onClick={() => setForkOpen(false)} disabled={forkBusy}>Cancel</Button>
            <Button onClick={() => void submitFork()} loading={forkBusy}>Create branch</Button>
          </>
        }
      >
        <form onSubmit={(e) => void submitFork(e)} className="space-y-4">
          <InlineError message={forkError} />
          <Input label="Name" value={forkName} onChange={(e) => setForkName(e.target.value)} required />
          <Textarea label="Description" value={forkDescription} onChange={(e) => setForkDescription(e.target.value)} />
          <Input
            label="Fork tick"
            type="number"
            min={0}
            max={timeline.current_tick}
            value={forkTick}
            onChange={(e) => setForkTick(Number(e.target.value) || 0)}
            hint="The child timeline inherits the exact snapshot and event history at this tick."
          />
        </form>
      </Modal>

      <Modal
        open={rulesOpen}
        title="Edit timeline rules"
        description={`Applies from base tick ${timeline.base_tick} onward. Available only before the timeline has advanced beyond its base tick.`}
        onClose={() => setRulesOpen(false)}
        size="xl"
        footer={
          <>
            <Button variant="outline" onClick={() => setRulesOpen(false)} disabled={rulesSaving}>Cancel</Button>
            <Button onClick={() => void saveRules()} loading={rulesSaving} disabled={!rulesDraft}>Save rules</Button>
          </>
        }
      >
        <div className="space-y-4">
          <InlineError message={rulesError} />
          {rulesDraft && (
            <RuleEditor rules={rulesDraft} onChange={setRulesDraft} factionIds={factionIds} />
          )}
        </div>
      </Modal>

      <ConfirmDialog
        open={deleteTimelineOpen}
        title="Delete timeline?"
        message={`Delete "${timeline.name}" and all of its snapshots and event history? The parent timeline and siblings are unaffected.`}
        confirmLabel="Delete timeline"
        loading={deleteTimelineBusy}
        onConfirm={() => void confirmDeleteTimeline()}
        onCancel={() => setDeleteTimelineOpen(false)}
      />
    </div>
  );
}

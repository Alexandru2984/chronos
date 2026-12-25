import { useEffect, useState } from 'react';
import {
  Activity,
  AlertCircle,
  CheckCircle2,
  FastForward,
  GitBranch,
  History,
  Play,
  ShieldCheck,
  Square,
} from 'lucide-react';
import {
  CartesianGrid,
  Legend,
  Line,
  LineChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts';
import { api } from '../api/client';
import type {
  ReplayVerification,
  SimulationJob,
  Snapshot,
  SnapshotSummary,
  Timeline,
} from '../types/models';

interface SimulationAndInspectorPanelProps {
  timeline: Timeline;
  snapshots: SnapshotSummary[];
  readOnly?: boolean;
  onRefreshTimelineData: () => Promise<void>;
  onOpenForkAtTick: (tick: number) => void;
}

export function SimulationAndInspectorPanel({
  timeline,
  snapshots,
  readOnly = false,
  onRefreshTimelineData,
  onOpenForkAtTick,
}: SimulationAndInspectorPanelProps) {
  const [customTicks, setCustomTicks] = useState(25);
  const [activeJob, setActiveJob] = useState<SimulationJob | null>(null);
  const [simBusy, setSimBusy] = useState(false);
  const [simError, setSimError] = useState('');

  const [inspectedTick, setInspectedTick] = useState<number>(timeline.current_tick);
  const [inspectedSnapshot, setInspectedSnapshot] = useState<Snapshot | null>(null);
  const [snapshotLoading, setSnapshotLoading] = useState(false);

  const [replayResult, setReplayResult] = useState<ReplayVerification | null>(null);
  const [replayBusy, setReplayBusy] = useState(false);

  useEffect(() => {
    setInspectedTick(timeline.current_tick);
    setReplayResult(null);
  }, [timeline.id, timeline.current_tick]);

  useEffect(() => {
    let cancelled = false;
    const loadSnap = async () => {
      setSnapshotLoading(true);
      try {
        const snap = await api.getSnapshotAtTick(timeline.id, inspectedTick);
        if (!cancelled) {
          setInspectedSnapshot(snap);
        }
      } catch {
        if (!cancelled) {
          setInspectedSnapshot(null);
        }
      } finally {
        if (!cancelled) {
          setSnapshotLoading(false);
        }
      }
    };
    void loadSnap();
    return () => {
      cancelled = true;
    };
  }, [timeline.id, inspectedTick, timeline.current_tick]);

  const runSimulation = async (ticks: number, syncMode: boolean) => {
    setSimError('');
    setSimBusy(true);
    setReplayResult(null);
    try {
      const job = await api.simulateTimeline(timeline.id, ticks, syncMode);
      setActiveJob(job);
      if (syncMode || job.status === 'completed') {
        await onRefreshTimelineData();
        setSimBusy(false);
        return;
      }

      // Subscribe to Server-Sent Events live job stream
      api.subscribeJobStream(
        job.id,
        (ev) => {
          setActiveJob(ev.job);
          if (['completed', 'cancelled', 'failed'].includes(ev.job.status)) {
            setSimBusy(false);
            void onRefreshTimelineData();
          }
        },
        () => {
          setSimBusy(false);
          void onRefreshTimelineData();
        }
      );
    } catch (err) {
      setSimBusy(false);
      setSimError(err instanceof Error ? err.message : 'Simulation failed');
    }
  };

  const handleCancelJob = async () => {
    if (!activeJob) return;
    try {
      const cancelled = await api.cancelJob(activeJob.id);
      setActiveJob(cancelled);
      setSimBusy(false);
      await onRefreshTimelineData();
    } catch (err) {
      setSimError(err instanceof Error ? err.message : 'Failed to cancel job');
    }
  };

  const handleVerifyReplay = async () => {
    setReplayBusy(true);
    setSimError('');
    try {
      const res = await api.verifyReplay(timeline.id);
      setReplayResult(res);
    } catch (err) {
      setSimError(err instanceof Error ? err.message : 'Replay verification failed');
    } finally {
      setReplayBusy(false);
    }
  };

  const isJobRunning = activeJob && (activeJob.status === 'queued' || activeJob.status === 'running');
  const progressPct =
    activeJob && activeJob.requested_ticks > 0
      ? Math.min(100, Math.round((activeJob.completed_ticks / activeJob.requested_ticks) * 100))
      : 0;

  return (
    <div className="space-y-6">
      {/* Simulation Control Panel */}
      {!readOnly && timeline.status === 'active' && (
        <div className="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 shadow-sm space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div>
              <h3 className="text-base font-semibold flex items-center gap-2">
                <Activity className="w-4 h-4 text-emerald-500" />
                Simulation Control Panel — <span className="text-sky-600 dark:text-sky-400">{timeline.name}</span>
              </h3>
              <p className="text-xs text-slate-500 dark:text-slate-400">
                Current committed tick: <strong className="font-mono">#{timeline.current_tick}</strong> (Max 1,000 ticks per job)
              </p>
            </div>

            <div className="flex flex-wrap items-center gap-2">
              <button
                type="button"
                disabled={simBusy || Boolean(isJobRunning)}
                onClick={() => void runSimulation(1, true)}
                data-testid="step-1-tick-btn"
                className="inline-flex items-center gap-1.5 px-3 py-2 rounded-lg text-xs font-semibold bg-emerald-600 hover:bg-emerald-500 text-white disabled:opacity-50"
              >
                <Play className="w-3.5 h-3.5" />
                +1 Tick
              </button>
              <button
                type="button"
                disabled={simBusy || Boolean(isJobRunning)}
                onClick={() => void runSimulation(10, true)}
                data-testid="step-10-ticks-btn"
                className="inline-flex items-center gap-1.5 px-3 py-2 rounded-lg text-xs font-semibold bg-sky-600 hover:bg-sky-500 text-white disabled:opacity-50"
              >
                <FastForward className="w-3.5 h-3.5" />
                +10 Ticks
              </button>
              <button
                type="button"
                disabled={simBusy || Boolean(isJobRunning)}
                onClick={() => void runSimulation(50, false)}
                className="inline-flex items-center gap-1.5 px-3 py-2 rounded-lg text-xs font-semibold border border-sky-600 text-sky-600 dark:text-sky-400 hover:bg-sky-50 dark:hover:bg-sky-950/40 disabled:opacity-50"
              >
                +50 Async
              </button>

              <div className="flex items-center gap-1.5 pl-1">
                <input
                  type="number"
                  min={1}
                  max={1000}
                  aria-label="Custom simulation ticks"
                  value={customTicks}
                  onChange={(e) => setCustomTicks(Math.max(1, Math.min(1000, Number(e.target.value) || 1)))}
                  className="w-20 px-2.5 py-1.5 rounded-lg text-xs font-mono border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800"
                />
                <button
                  type="button"
                  disabled={simBusy || Boolean(isJobRunning)}
                  onClick={() => void runSimulation(customTicks, false)}
                  data-testid="run-async-job-btn"
                  className="px-3 py-2 rounded-lg text-xs font-semibold bg-indigo-600 hover:bg-indigo-500 text-white disabled:opacity-50"
                >
                  Run Job
                </button>
              </div>
            </div>
          </div>

          {simError && (
            <div className="p-3 rounded-lg text-xs bg-rose-50 text-rose-700 dark:bg-rose-950/60 dark:text-rose-300 border border-rose-200 dark:border-rose-800 flex items-center gap-2">
              <AlertCircle className="w-4 h-4 shrink-0" />
              <span>{simError}</span>
            </div>
          )}

          {/* Live Job Progress via SSE */}
          {activeJob && (
            <div
              data-testid="simulation-job-status"
              className="p-3.5 rounded-lg border border-slate-200 dark:border-slate-800 bg-slate-50 dark:bg-slate-950/60 space-y-2"
            >
              <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
                <div className="flex items-center gap-2">
                  <span className="font-semibold">Job {activeJob.id.slice(0, 8)}</span>
                  <span
                    className={`px-2 py-0.5 rounded-full font-semibold uppercase text-[10px] ${
                      activeJob.status === 'completed'
                        ? 'bg-emerald-100 text-emerald-800 dark:bg-emerald-950 dark:text-emerald-300'
                        : activeJob.status === 'cancelled'
                        ? 'bg-amber-100 text-amber-800 dark:bg-amber-950 dark:text-amber-300'
                        : activeJob.status === 'failed'
                        ? 'bg-rose-100 text-rose-800 dark:bg-rose-950 dark:text-rose-300'
                        : 'bg-sky-100 text-sky-800 dark:bg-sky-950 dark:text-sky-300'
                    }`}
                  >
                    {activeJob.status}
                  </span>
                  <span className="font-mono text-slate-600 dark:text-slate-400">
                    {activeJob.completed_ticks} / {activeJob.requested_ticks} ticks (Tick #{activeJob.current_tick})
                  </span>
                </div>

                {isJobRunning && (
                  <button
                    type="button"
                    onClick={() => void handleCancelJob()}
                    className="inline-flex items-center gap-1 px-2.5 py-1 rounded-md text-xs font-semibold bg-rose-600 hover:bg-rose-500 text-white"
                  >
                    <Square className="w-3 h-3" />
                    Cancel Job
                  </button>
                )}
              </div>

              <div className="w-full h-2 rounded-full bg-slate-200 dark:bg-slate-800 overflow-hidden">
                <div
                  className="h-full bg-gradient-to-r from-sky-500 to-emerald-500 transition-all duration-150"
                  style={{ width: `${progressPct}%` }}
                />
              </div>

              {activeJob.error_message && (
                <div className="text-xs text-rose-600 dark:text-rose-400">{activeJob.error_message}</div>
              )}
            </div>
          )}
        </div>
      )}

      {/* Historical Charts (Recharts) */}
      <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
        <div className="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 shadow-sm">
          <h4 className="text-sm font-semibold mb-3">Historical Population &amp; Resources</h4>
          <div className="h-60 w-full">
            <ResponsiveContainer width="100%" height="100%">
              <LineChart data={snapshots}>
                <CartesianGrid strokeDasharray="3 3" opacity={0.2} />
                <XAxis dataKey="tick" tick={{ fontSize: 11 }} />
                <YAxis tick={{ fontSize: 11 }} />
                <Tooltip />
                <Legend wrapperStyle={{ fontSize: 11 }} />
                <Line type="monotone" dataKey="total_population" name="Population" stroke="#0284c7" strokeWidth={2} dot={false} />
                <Line type="monotone" dataKey="total_food" name="Food" stroke="#10b981" strokeWidth={2} dot={false} />
                <Line type="monotone" dataKey="total_energy" name="Energy" stroke="#f59e0b" strokeWidth={1.8} dot={false} />
                <Line type="monotone" dataKey="total_materials" name="Materials" stroke="#8b5cf6" strokeWidth={1.8} dot={false} />
              </LineChart>
            </ResponsiveContainer>
          </div>
        </div>

        <div className="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 shadow-sm">
          <h4 className="text-sm font-semibold mb-3">Average Stability &amp; Technology Evolution</h4>
          <div className="h-60 w-full">
            <ResponsiveContainer width="100%" height="100%">
              <LineChart data={snapshots}>
                <CartesianGrid strokeDasharray="3 3" opacity={0.2} />
                <XAxis dataKey="tick" tick={{ fontSize: 11 }} />
                <YAxis domain={[0, 1000]} tick={{ fontSize: 11 }} />
                <Tooltip />
                <Legend wrapperStyle={{ fontSize: 11 }} />
                <Line type="monotone" dataKey="average_stability" name="Avg Stability" stroke="#14b8a6" strokeWidth={2} dot={false} />
                <Line type="monotone" dataKey="average_technology" name="Avg Technology" stroke="#6366f1" strokeWidth={2} dot={false} />
              </LineChart>
            </ResponsiveContainer>
          </div>
        </div>
      </div>

      {/* Historical State Inspector & Replay Verifier */}
      <div className="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 shadow-sm space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h3 className="text-base font-semibold flex items-center gap-2">
              <History className="w-4 h-4 text-indigo-500" />
              Historical Snapshot Inspector (Tick #{inspectedTick} of #{timeline.current_tick})
            </h3>
            {inspectedSnapshot && (
              <p className="text-[11px] font-mono text-slate-500 dark:text-slate-400 break-all mt-0.5">
                Canonical SHA-256: {inspectedSnapshot.state_hash}
              </p>
            )}
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              disabled={replayBusy}
              onClick={() => void handleVerifyReplay()}
              className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-semibold border border-slate-300 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800"
            >
              <ShieldCheck className="w-4 h-4 text-emerald-500" />
              {replayBusy ? 'Replaying...' : 'Verify Deterministic Replay'}
            </button>
            {!readOnly && (
              <button
                type="button"
                onClick={() => onOpenForkAtTick(inspectedTick)}
                data-testid="fork-from-inspector-btn"
                className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-semibold bg-sky-600 hover:bg-sky-500 text-white"
              >
                <GitBranch className="w-3.5 h-3.5" />
                Branch From Tick #{inspectedTick}
              </button>
            )}
          </div>
        </div>

        {replayResult && (
          <div
            className={`p-3 rounded-lg text-xs flex items-center gap-2 border ${
              replayResult.deterministic
                ? 'bg-emerald-50 text-emerald-800 border-emerald-200 dark:bg-emerald-950/50 dark:text-emerald-300 dark:border-emerald-800'
                : 'bg-rose-50 text-rose-800 border-rose-200 dark:bg-rose-950/50 dark:text-rose-300 dark:border-rose-800'
            }`}
          >
            <CheckCircle2 className="w-4 h-4 shrink-0" />
            <span>
              {replayResult.deterministic
                ? `Deterministic Replay Verified: ${replayResult.verified_ticks} ticks recomputed (Tick #${replayResult.from_tick} -> #${replayResult.to_tick}). Final SHA-256 ${replayResult.final_state_hash.slice(0, 16)}... matched identically.`
                : `Replay hash mismatch detected at tick #${replayResult.mismatch_tick}!`}
            </span>
          </div>
        )}

        {/* Tick Scrubber */}
        <div className="flex items-center gap-3 p-3 rounded-lg bg-slate-50 dark:bg-slate-950/50 border border-slate-200 dark:border-slate-800">
          <span className="text-xs font-semibold text-slate-500">Tick #0</span>
          <input
            type="range"
            min={0}
            max={timeline.current_tick}
            aria-label="Inspect historical tick slider"
            value={inspectedTick}
            onChange={(e) => setInspectedTick(Number(e.target.value))}
            className="flex-1"
          />
          <span className="text-xs font-semibold text-slate-500">#{timeline.current_tick}</span>
          <input
            type="number"
            min={0}
            max={timeline.current_tick}
            aria-label="Inspect historical tick input"
            value={inspectedTick}
            onChange={(e) =>
              setInspectedTick(Math.max(0, Math.min(timeline.current_tick, Number(e.target.value) || 0)))
            }
            className="w-20 px-2 py-1 rounded-md text-xs font-mono border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900"
          />
        </div>

        {snapshotLoading ? (
          <div className="py-8 text-center text-sm text-slate-500">Loading historical snapshot...</div>
        ) : !inspectedSnapshot ? (
          <div className="py-8 text-center text-sm text-slate-500">Snapshot unavailable for tick #{inspectedTick}.</div>
        ) : (
          <div className="space-y-4">
            <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-3">
              {inspectedSnapshot.state.factions.map((f) => (
                <div
                  key={f.id}
                  data-testid={`snapshot-faction-${f.id}`}
                  className="rounded-xl border border-slate-200 dark:border-slate-800 p-4 bg-slate-50/70 dark:bg-slate-950/50 space-y-2"
                >
                  <div className="flex items-center justify-between">
                    <div>
                      <div className="font-semibold text-sm">{f.name}</div>
                      <div className="text-[11px] font-mono text-slate-500">{f.id}</div>
                    </div>
                    {f.shortage ? (
                      <span className="px-2 py-0.5 rounded-full text-[11px] font-semibold bg-rose-100 text-rose-700 dark:bg-rose-950 dark:text-rose-300">
                        Shortage
                      </span>
                    ) : (
                      <span className="px-2 py-0.5 rounded-full text-[11px] font-semibold bg-emerald-100 text-emerald-700 dark:bg-emerald-950 dark:text-emerald-300">
                        Nominal
                      </span>
                    )}
                  </div>

                  <div className="grid grid-cols-3 gap-2 text-xs pt-1">
                    <StatBox label="Population" value={f.population} />
                    <StatBox label="Food" value={f.food} />
                    <StatBox label="Energy" value={f.energy} />
                    <StatBox label="Materials" value={f.materials} />
                    <StatBox label="Tech" value={`${f.technology}/1000`} />
                    <StatBox label="Stability" value={`${f.stability}/1000`} />
                  </div>
                </div>
              ))}
            </div>

            {inspectedSnapshot.state.relationships.length > 0 && (
              <div className="pt-2">
                <h4 className="text-xs font-semibold uppercase tracking-wider text-slate-500 mb-2">
                  Diplomatic Stances at Tick #{inspectedTick}
                </h4>
                <div className="flex flex-wrap gap-2">
                  {inspectedSnapshot.state.relationships.map((r) => (
                    <span
                      key={`${r.source_faction_id}->${r.target_faction_id}`}
                      className="text-xs px-2.5 py-1 rounded-lg border border-slate-200 dark:border-slate-800 bg-slate-50 dark:bg-slate-950"
                    >
                      {r.source_faction_id} &rarr; {r.target_faction_id}:{' '}
                      <strong>
                        {r.status} ({r.score > 0 ? `+${r.score}` : r.score})
                      </strong>
                    </span>
                  ))}
                </div>
              </div>
            )}
          </div>
        )}
      </div>
    </div>
  );
}

function StatBox({ label, value }: { label: string; value: number | string }) {
  return (
    <div className="p-2 rounded-lg bg-white dark:bg-slate-900 border border-slate-200/80 dark:border-slate-800">
      <div className="text-[10px] text-slate-500 dark:text-slate-400">{label}</div>
      <div className="font-mono font-semibold text-xs mt-0.5">
        {typeof value === 'number' ? value.toLocaleString() : value}
      </div>
    </div>
  );
}

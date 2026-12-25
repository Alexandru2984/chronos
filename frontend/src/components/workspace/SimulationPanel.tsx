import React, { useEffect, useState } from 'react';
import {
  Archive,
  CheckCircle2,
  GitBranch,
  Play,
  RefreshCw,
  Square,
  StepForward,
  Trash2,
} from 'lucide-react';
import { api, ApiError, subscribeJobStream } from '../../api/client';
import type { JobProgressEvent, ReplayResult, SimulationJob, Timeline } from '../../types/chronos';
import { shortHash } from '../../utils/format';
import { ConfirmDialog } from '../ConfirmDialog';

interface SimulationPanelProps {
  timeline: Timeline;
  readOnly: boolean;
  maxJobTicks: number;
  onTimelineMutated: () => Promise<void>;
  onSelectTimeline: (id: string) => void;
}

export function SimulationPanel({
  timeline,
  readOnly,
  maxJobTicks,
  onTimelineMutated,
  onSelectTimeline,
}: SimulationPanelProps) {
  const [ticksToRun, setTicksToRun] = useState(25);
  const [activeJob, setActiveJob] = useState<SimulationJob | null>(null);
  const [liveProgress, setLiveProgress] = useState<JobProgressEvent | null>(null);
  const [replayResult, setReplayResult] = useState<ReplayResult | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  // Fork modal state
  const [forkOpen, setForkOpen] = useState(false);
  const [forkName, setForkName] = useState('');
  const [forkDesc, setForkDesc] = useState('');
  const [forkTick, setForkTick] = useState(timeline.current_tick);

  // Rename state
  const [editingName, setEditingName] = useState(false);
  const [nameDraft, setNameDraft] = useState(timeline.name);
  const [confirmDelete, setConfirmDelete] = useState(false);

  useEffect(() => {
    setForkTick(timeline.current_tick);
    setNameDraft(timeline.name);
    setReplayResult(null);
    setError('');
  }, [timeline.id, timeline.current_tick, timeline.name]);

  // Attach SSE listener when an async job is active
  useEffect(() => {
    if (!activeJob || ['completed', 'cancelled', 'failed'].includes(activeJob.status)) {
      return;
    }
    const unsub = subscribeJobStream(
      activeJob.id,
      (ev) => {
        setLiveProgress(ev);
        if (ev.status === 'completed' || ev.status === 'cancelled' || ev.status === 'failed') {
          setActiveJob((prev) =>
            prev
              ? {
                  ...prev,
                  status: ev.status,
                  current_tick: ev.current_tick,
                  error_message: ev.error_message || prev.error_message,
                }
              : null
          );
          void onTimelineMutated();
        }
      },
      () => {
        // Fallback poll if SSE closes early
        api
          .getJob(activeJob.id)
          .then((res) => {
            setActiveJob(res.job);
            if (['completed', 'cancelled', 'failed'].includes(res.job.status)) {
              void onTimelineMutated();
            }
          })
          .catch(() => {});
      }
    );
    return unsub;
  }, [activeJob?.id, activeJob?.status, onTimelineMutated]);

  const handleStepOne = async () => {
    setError('');
    setBusy(true);
    try {
      await api.simulateTimeline(timeline.id, 1, false);
      await onTimelineMutated();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Simulation step failed');
    } finally {
      setBusy(false);
    }
  };

  const handleRunMulti = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    setBusy(true);
    try {
      const res = await api.simulateTimeline(timeline.id, ticksToRun, true);
      setActiveJob(res.job);
      setLiveProgress({
        type: 'status',
        job_id: res.job.id,
        timeline_id: res.job.timeline_id,
        status: res.job.status,
        start_tick: res.job.start_tick,
        current_tick: res.job.current_tick,
        target_tick: res.job.target_tick,
      });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to start simulation job');
    } finally {
      setBusy(false);
    }
  };

  const handleCancelJob = async () => {
    if (!activeJob) return;
    try {
      const res = await api.cancelJob(activeJob.id);
      setActiveJob(res.job);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Unable to cancel job');
    }
  };

  const handleReplay = async () => {
    setError('');
    setBusy(true);
    try {
      const res = await api.replayTimeline(timeline.id);
      setReplayResult(res);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Replay verification failed');
    } finally {
      setBusy(false);
    }
  };

  const handleForkSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    setBusy(true);
    try {
      const res = await api.forkTimeline(timeline.id, {
        fork_tick: forkTick,
        name: forkName.trim(),
        description: forkDesc.trim(),
      });
      setForkOpen(false);
      setForkName('');
      setForkDesc('');
      await onTimelineMutated();
      onSelectTimeline(res.timeline.id);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to branch timeline');
    } finally {
      setBusy(false);
    }
  };

  const handleRename = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!nameDraft.trim()) return;
    setBusy(true);
    try {
      await api.updateTimeline(timeline.id, { name: nameDraft.trim(), description: timeline.description });
      setEditingName(false);
      await onTimelineMutated();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to rename timeline');
    } finally {
      setBusy(false);
    }
  };

  const handleArchiveToggle = async () => {
    setBusy(true);
    try {
      await api.updateTimeline(timeline.id, {
        name: timeline.name,
        description: timeline.description,
        status: timeline.status === 'archived' ? 'active' : 'archived',
      });
      await onTimelineMutated();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to update timeline status');
    } finally {
      setBusy(false);
    }
  };

  const handleDeleteTimeline = async () => {
    setBusy(true);
    try {
      await api.deleteTimeline(timeline.id);
      setConfirmDelete(false);
      await onTimelineMutated();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to delete timeline');
      setConfirmDelete(false);
    } finally {
      setBusy(false);
    }
  };

  const jobRunning = activeJob && (activeJob.status === 'queued' || activeJob.status === 'running');
  const progressPct =
    liveProgress && liveProgress.target_tick > liveProgress.start_tick
      ? Math.min(
          100,
          Math.round(
            ((liveProgress.current_tick - liveProgress.start_tick) /
              (liveProgress.target_tick - liveProgress.start_tick)) *
              100
          )
        )
      : 0;

  return (
    <div className="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 space-y-4">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div>
          {editingName ? (
            <form onSubmit={handleRename} className="flex items-center gap-2">
              <input
                type="text"
                value={nameDraft}
                onChange={(e) => setNameDraft(e.target.value)}
                className="rounded-lg border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-2.5 py-1 text-sm font-semibold"
              />
              <button
                type="submit"
                className="px-2.5 py-1 rounded-lg bg-cosmos-600 text-white text-xs font-semibold"
              >
                Save
              </button>
              <button
                type="button"
                onClick={() => setEditingName(false)}
                className="px-2.5 py-1 rounded-lg border border-slate-300 dark:border-slate-700 text-xs"
              >
                Cancel
              </button>
            </form>
          ) : (
            <div className="flex items-center gap-2.5">
              <h3 className="text-lg font-bold text-slate-900 dark:text-white">{timeline.name}</h3>
              <span className="px-2 py-0.5 rounded-full text-xs font-mono bg-cosmos-500/15 text-cosmos-600 dark:text-cosmos-300">
                Tick {timeline.current_tick}
              </span>
              {timeline.fork_tick > 0 && (
                <span className="text-xs text-slate-500 font-mono">Forked @ t={timeline.fork_tick}</span>
              )}
              {!readOnly && (
                <button
                  type="button"
                  onClick={() => setEditingName(true)}
                  className="text-xs text-cosmos-500 hover:underline"
                >
                  Rename
                </button>
              )}
            </div>
          )}
          <p className="text-xs text-slate-500 dark:text-slate-400 mt-1">
            {timeline.description || 'Independent deterministic timeline branch.'}
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <button
            type="button"
            disabled={busy || Boolean(jobRunning)}
            onClick={handleReplay}
            className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium border border-slate-300 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800 disabled:opacity-50"
          >
            <RefreshCw className="w-3.5 h-3.5" />
            Verify Replay
          </button>

          {!readOnly && (
            <>
              <button
                type="button"
                onClick={() => {
                  setForkTick(timeline.current_tick);
                  setForkOpen(true);
                }}
                className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-semibold bg-emerald-600 hover:bg-emerald-700 text-white"
              >
                <GitBranch className="w-3.5 h-3.5" />
                Branch Timeline
              </button>
              <button
                type="button"
                disabled={busy}
                onClick={handleArchiveToggle}
                className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium border border-slate-300 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800"
              >
                <Archive className="w-3.5 h-3.5" />
                {timeline.status === 'archived' ? 'Restore' : 'Archive'}
              </button>
              {!timeline.is_root && (
                <button
                  type="button"
                  disabled={busy}
                  onClick={() => setConfirmDelete(true)}
                  aria-label="Delete timeline"
                  className="p-1.5 rounded-lg text-slate-400 hover:text-rose-500 hover:bg-rose-500/10"
                >
                  <Trash2 className="w-4 h-4" />
                </button>
              )}
            </>
          )}
        </div>
      </div>

      {error && (
        <div
          role="alert"
          className="rounded-lg border border-rose-500/30 bg-rose-500/10 px-3.5 py-2.5 text-xs text-rose-700 dark:text-rose-300"
        >
          {error}
        </div>
      )}

      {!readOnly && timeline.status !== 'archived' && (
        <div className="flex flex-wrap items-center gap-3 pt-3 border-t border-slate-100 dark:border-slate-800">
          <button
            type="button"
            disabled={busy || Boolean(jobRunning)}
            onClick={handleStepOne}
            className="inline-flex items-center gap-1.5 px-4 py-2 rounded-lg text-sm font-semibold bg-cosmos-600 hover:bg-cosmos-700 text-white disabled:opacity-50"
          >
            <StepForward className="w-4 h-4" />
            Step +1 Tick
          </button>

          <form onSubmit={handleRunMulti} className="flex flex-wrap items-center gap-2">
            <label className="sr-only" htmlFor="sim-ticks-input">
              Ticks to simulate
            </label>
            <input
              id="sim-ticks-input"
              type="number"
              min={1}
              max={maxJobTicks}
              value={ticksToRun}
              onChange={(e) => setTicksToRun(Math.max(1, Math.min(maxJobTicks, parseInt(e.target.value, 10) || 1)))}
              className="w-24 rounded-lg border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-3 py-2 text-sm font-mono"
            />
            <button
              type="submit"
              disabled={busy || Boolean(jobRunning)}
              className="inline-flex items-center gap-1.5 px-4 py-2 rounded-lg text-sm font-semibold bg-indigo-600 hover:bg-indigo-700 text-white disabled:opacity-50"
            >
              <Play className="w-4 h-4" />
              Run Ticks
            </button>
            {[10, 50, 100].map((preset) => (
              <button
                key={preset}
                type="button"
                disabled={Boolean(jobRunning)}
                onClick={() => setTicksToRun(preset)}
                className="px-2.5 py-1.5 rounded-lg text-xs font-mono border border-slate-200 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800"
              >
                +{preset}
              </button>
            ))}
          </form>
        </div>
      )}

      {liveProgress && activeJob && (
        <div className="rounded-xl border border-cosmos-500/30 bg-cosmos-500/5 p-4 space-y-2.5">
          <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
            <span className="font-semibold uppercase tracking-wider text-cosmos-600 dark:text-cosmos-300">
              Job {activeJob.status} — Tick {liveProgress.current_tick} / {liveProgress.target_tick} ({progressPct}%)
            </span>
            <div className="flex items-center gap-3">
              {liveProgress.state_hash && (
                <span className="font-mono text-slate-500">Hash: {shortHash(liveProgress.state_hash)}</span>
              )}
              {jobRunning && (
                <button
                  type="button"
                  onClick={handleCancelJob}
                  className="inline-flex items-center gap-1 px-2.5 py-1 rounded-md bg-rose-600 hover:bg-rose-700 text-white font-semibold"
                >
                  <Square className="w-3 h-3" />
                  Cancel
                </button>
              )}
            </div>
          </div>
          <div className="w-full h-2 rounded-full bg-slate-200 dark:bg-slate-800 overflow-hidden">
            <div
              className="h-full bg-gradient-to-r from-cosmos-500 to-emerald-500 transition-all duration-150"
              style={{ width: `${progressPct}%` }}
            />
          </div>
          {liveProgress.error_message && (
            <p className="text-xs text-rose-500">{liveProgress.error_message}</p>
          )}
        </div>
      )}

      {replayResult && (
        <div
          className={`rounded-lg border px-4 py-3 text-xs flex flex-wrap items-center justify-between gap-2 ${
            replayResult.consistent
              ? 'border-emerald-500/30 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300'
              : 'border-rose-500/30 bg-rose-500/10 text-rose-700 dark:text-rose-300'
          }`}
        >
          <span className="inline-flex items-center gap-2 font-medium">
            <CheckCircle2 className="w-4 h-4" />
            {replayResult.consistent
              ? `Deterministic Replay Verified: ${replayResult.ticks_verified} ticks (${replayResult.from_tick}→${replayResult.to_tick}) match persisted canonical SHA-256 hashes.`
              : `Replay divergence detected at tick ${replayResult.mismatch_tick}.`}
          </span>
          <span className="font-mono">Final SHA-256: {shortHash(replayResult.final_hash)}</span>
        </div>
      )}

      {/* Fork Modal */}
      {forkOpen && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/70 backdrop-blur-sm p-4"
          role="dialog"
          aria-modal="true"
          aria-labelledby="fork-dialog-title"
        >
          <form
            onSubmit={handleForkSubmit}
            className="w-full max-w-md rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-6 space-y-4 shadow-2xl"
          >
            <h3 id="fork-dialog-title" className="text-lg font-bold text-slate-900 dark:text-white">
              Branch from &ldquo;{timeline.name}&rdquo;
            </h3>
            <p className="text-xs text-slate-500 dark:text-slate-400">
              The new timeline inherits the exact committed state, rules, and event history at the chosen fork tick without ever mutating its parent.
            </p>

            <label className="block space-y-1">
              <span className="text-xs font-medium">Branch Name *</span>
              <input
                type="text"
                required
                value={forkName}
                onChange={(e) => setForkName(e.target.value)}
                placeholder="e.g. Cooperative Future"
                className="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-3 py-2 text-sm"
              />
            </label>

            <label className="block space-y-1">
              <span className="text-xs font-medium">Description</span>
              <input
                type="text"
                value={forkDesc}
                onChange={(e) => setForkDesc(e.target.value)}
                placeholder="What hypothesis does this branch test?"
                className="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-3 py-2 text-sm"
              />
            </label>

            <label className="block space-y-1">
              <span className="text-xs font-medium">
                Historical Fork Tick (0 – {timeline.current_tick})
              </span>
              <input
                type="number"
                required
                min={0}
                max={timeline.current_tick}
                value={forkTick}
                onChange={(e) => setForkTick(parseInt(e.target.value, 10) || 0)}
                className="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-3 py-2 text-sm font-mono"
              />
            </label>

            <div className="flex justify-end gap-2 pt-2">
              <button
                type="button"
                onClick={() => setForkOpen(false)}
                className="px-4 py-2 rounded-lg text-sm border border-slate-300 dark:border-slate-700"
              >
                Cancel
              </button>
              <button
                type="submit"
                disabled={busy || !forkName.trim()}
                className="px-4 py-2 rounded-lg text-sm font-semibold bg-emerald-600 hover:bg-emerald-700 text-white disabled:opacity-50"
              >
                {busy ? 'Branching…' : 'Create Branch'}
              </button>
            </div>
          </form>
        </div>
      )}

      <ConfirmDialog
        open={confirmDelete}
        title="Delete Timeline?"
        message={`Delete "${timeline.name}" and its committed snapshots? Timelines with child branches cannot be deleted until their children are removed.`}
        confirmLabel="Delete Timeline"
        busy={busy}
        onConfirm={handleDeleteTimeline}
        onCancel={() => setConfirmDelete(false)}
      />
    </div>
  );
}

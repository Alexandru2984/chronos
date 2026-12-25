import { useEffect, useRef, useState, type FormEvent } from 'react';
import { api } from '../api/client';
import type { Job, Timeline } from '../api/types';
import { Button, ErrorBanner, IntField } from './ui';

export const isFinished = (job: Job) => job.status === 'succeeded' || job.status === 'failed' || job.status === 'cancelled';

/**
 * Follows a job through server-sent events. The browser reconnects a dropped
 * stream by itself; if the server refuses it, the job is polled instead.
 */
export function useJob(jobId: string | undefined, onFinished: (job: Job) => void) {
  const [job, setJob] = useState<Job>();
  const finished = useRef(onFinished);
  finished.current = onFinished;

  useEffect(() => {
    setJob(undefined);
    if (!jobId) return;
    let done = false;
    let timer: number | undefined;
    const receive = (next: Job) => {
      if (done) return;
      setJob(next);
      if (isFinished(next)) {
        done = true;
        source.close();
        window.clearTimeout(timer);
        finished.current(next);
      }
    };
    const poll = () => {
      api
        .get<Job>(`/jobs/${jobId}`)
        .then(receive)
        .catch(() => undefined)
        .finally(() => {
          if (!done) timer = window.setTimeout(poll, 1500);
        });
    };
    const source = new EventSource(`/api/v1/jobs/${jobId}/stream`);
    const handle = (event: MessageEvent<string>) => receive(JSON.parse(event.data) as Job);
    source.addEventListener('progress', handle);
    source.addEventListener('done', handle);
    source.onerror = () => {
      if (!done && source.readyState === EventSource.CLOSED && timer === undefined) poll();
    };
    return () => {
      done = true;
      source.close();
      window.clearTimeout(timer);
    };
  }, [jobId]);

  return job;
}

interface Props {
  timeline: Timeline;
  canRun: boolean;
  /** Called after a job starts or ends so the timeline can be reloaded. */
  onChange: () => void;
}

export function SimulationPanel({ timeline, canRun, onChange }: Props) {
  const [ticks, setTicks] = useState(10);
  const [jobId, setJobId] = useState<string>();
  const [result, setResult] = useState<Job>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>();

  // Resume following a job that was already running when the page opened.
  const activeId = timeline.activeJobId ?? undefined;
  useEffect(() => {
    if (activeId) setJobId(activeId);
  }, [activeId]);

  const job = useJob(jobId, (finished) => {
    setResult(finished);
    setJobId(undefined);
    onChange();
  });
  const active = Boolean(jobId);

  const start = async (count: number) => {
    setBusy(true);
    setError(undefined);
    setResult(undefined);
    try {
      const created = await api.post<Job>(`/timelines/${timeline.id}/simulate`, { ticks: count });
      setJobId(created.id);
      onChange();
    } catch (failure) {
      setError(failure);
    } finally {
      setBusy(false);
    }
  };
  const cancel = async () => {
    setError(undefined);
    try {
      await api.post(`/jobs/${jobId}/cancel`);
    } catch (failure) {
      setError(failure);
    }
  };
  const submit = (event: FormEvent) => {
    event.preventDefault();
    void start(ticks);
  };

  return (
    <section aria-label="Simulation control" className="card space-y-3">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <p>
          <span className="block text-sm text-muted">Current tick</span>
          <span className="text-3xl font-semibold" data-testid="current-tick">
            {job ? job.startTick + job.completedTicks : timeline.currentTick}
          </span>
        </p>
        {canRun && (
          <form onSubmit={submit} className="flex flex-wrap items-end gap-2">
            <Button onClick={() => start(1)} disabled={active || busy}>
              Advance 1 tick
            </Button>
            <IntField label="Ticks" min={1} max={1000} value={ticks} onChange={setTicks} wrapperClassName="w-28" />
            <Button type="submit" variant="primary" busy={busy} disabled={active || ticks < 1}>
              Run simulation
            </Button>
          </form>
        )}
      </div>
      {active && (
        <div className="space-y-1">
          <div className="flex items-center justify-between gap-2 text-sm">
            <label htmlFor="job-progress">
              {!job || job.status === 'queued'
                ? 'Waiting for a worker…'
                : `Simulating: ${job.completedTicks} of ${job.requestedTicks} ticks`}
              {job?.cancelRequested ? ' — cancelling' : ''}
            </label>
            {canRun && (
              <Button small variant="danger" onClick={cancel} disabled={job?.cancelRequested}>
                Cancel
              </Button>
            )}
          </div>
          <progress id="job-progress" className="h-2 w-full accent-[var(--accent)]" max={job?.requestedTicks ?? 1} value={job?.completedTicks ?? 0} />
        </div>
      )}
      <p role="status" className={`text-sm ${result?.status === 'failed' ? 'text-danger' : 'text-muted'}`}>
        {result?.status === 'succeeded' && `Simulation finished: ${result.completedTicks} ticks committed.`}
        {result?.status === 'cancelled' && `Simulation cancelled after ${result.completedTicks} committed ticks.`}
        {result?.status === 'failed' && `Simulation failed: ${result.error}`}
      </p>
      <ErrorBanner error={error} />
    </section>
  );
}

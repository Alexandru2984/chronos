import { useEffect, useState } from 'react';
import { api } from '../api/client';
import type { Snapshot, SnapshotPage, Timeline } from '../api/types';
import { useLoad } from '../lib/useLoad';
import { HistoryChart, MAX_SERIES, seriesColor, type Row, type Series } from './Charts';
import { ExecutionList, FACTION_METRICS, factionName, RelationshipList, StateTable, type FactionMetric } from './StateView';
import { Button, ErrorBanner, IntField, Loading, SelectField } from './ui';

export function chartData(page: SnapshotPage, metric: FactionMetric, mode: 'factions' | 'totals', timeline: Timeline): { rows: Row[]; series: Series[] } {
  if (mode === 'totals') {
    const label = metric === 'technology' || metric === 'stability' ? `Mean ${metric}` : `Total ${metric}`;
    return {
      series: [{ key: 'total', label, color: seriesColor(0) }],
      rows: page.snapshots.map((s) => ({ tick: s.tick, total: s.totals[metric] })),
    };
  }
  // Slots follow the sorted faction keys, so a faction keeps its colour.
  const keys = Object.keys(timeline.factions ?? {})
    .sort()
    .slice(0, MAX_SERIES);
  return {
    series: keys.map((key, i) => ({ key, label: factionName(timeline.factions ?? {}, key), color: seriesColor(i) })),
    rows: page.snapshots.map((s) => {
      const row: Row = { tick: s.tick };
      for (const f of s.factions ?? []) if (keys.includes(f.key)) row[f.key] = f[metric];
      return row;
    }),
  };
}

export function HistoryCharts({ timeline }: { timeline: Timeline }) {
  const [metric, setMetric] = useState<FactionMetric>('population');
  const [mode, setMode] = useState<'factions' | 'totals'>('factions');
  const page = useLoad(`series:${timeline.id}:${timeline.currentTick}:${timeline.hash}`, (signal) =>
    api.get<SnapshotPage>(`/timelines/${timeline.id}/snapshots?limit=200&factions=true`, signal),
  );
  const data = page.data && chartData(page.data, metric, mode, timeline);
  const factionCount = Object.keys(timeline.factions ?? {}).length;

  return (
    <section className="card space-y-3" aria-label="History charts">
      <div className="flex flex-wrap gap-3">
        <SelectField label="Measure" value={metric} onChange={(e) => setMetric(e.target.value as FactionMetric)} wrapperClassName="w-44">
          {FACTION_METRICS.map((m) => (
            <option key={m} value={m}>
              {m}
            </option>
          ))}
        </SelectField>
        <SelectField label="Show" value={mode} onChange={(e) => setMode(e.target.value as typeof mode)} wrapperClassName="w-44">
          <option value="factions">Each faction</option>
          <option value="totals">All combined</option>
        </SelectField>
      </div>
      <ErrorBanner error={page.error} onRetry={page.reload} />
      {!data ? <Loading /> : <HistoryChart title={`${metric[0]!.toUpperCase()}${metric.slice(1)} over time`} rows={data.rows} series={data.series} />}
      {mode === 'factions' && factionCount > MAX_SERIES && (
        <p className="text-xs text-muted">
          Showing the first {MAX_SERIES} of {factionCount} factions. The state table lists all of them.
        </p>
      )}
      {page.data && page.data.step > 1 && <p className="text-xs text-muted">Sampled every {page.data.step} ticks.</p>}
    </section>
  );
}

interface InspectorProps {
  timeline: Timeline;
  onBranch: ((tick: number) => void) | undefined;
}

export function Inspector({ timeline, onBranch }: InspectorProps) {
  const [tick, setTick] = useState(timeline.currentTick);
  const [other, setOther] = useState(Math.max(0, timeline.currentTick - 1));
  useEffect(() => {
    setTick(timeline.currentTick);
    setOther(Math.max(0, timeline.currentTick - 1));
  }, [timeline.id, timeline.currentTick]);

  const clamp = (v: number) => Math.max(0, Math.min(timeline.currentTick, v));
  const selected = clamp(tick);
  const compared = clamp(other);
  const load = (t: number) => (signal: AbortSignal) => api.get<Snapshot>(`/timelines/${timeline.id}/snapshots/${t}`, signal);
  const snapshot = useLoad(`snap:${timeline.id}:${selected}:${timeline.currentTick === 0 ? timeline.hash : ''}`, load(selected));
  const base = useLoad(`snap:${timeline.id}:${compared}:${timeline.currentTick === 0 ? timeline.hash : ''}`, load(compared));
  const data = snapshot.data;

  return (
    <section className="card space-y-4" aria-label="Historical state inspector">
      <div className="flex flex-wrap items-end gap-3">
        <Button onClick={() => setTick(clamp(selected - 1))} disabled={selected === 0} aria-label="Previous tick">
          ←
        </Button>
        <IntField label="Inspect tick" max={timeline.currentTick} value={selected} onChange={(v) => setTick(clamp(v))} wrapperClassName="w-28" />
        <Button onClick={() => setTick(clamp(selected + 1))} disabled={selected === timeline.currentTick} aria-label="Next tick">
          →
        </Button>
        <label className="min-w-40 flex-1 text-sm">
          <span className="sr-only">Tick slider</span>
          <input type="range" min={0} max={timeline.currentTick} value={selected} onChange={(e) => setTick(Number(e.target.value))} className="w-full accent-[var(--accent)]" />
        </label>
        <IntField label="Compare with tick" max={timeline.currentTick} value={compared} onChange={(v) => setOther(clamp(v))} wrapperClassName="w-36" />
        {onBranch && (
          <Button variant="primary" onClick={() => onBranch(selected)}>
            Branch from tick {selected}
          </Button>
        )}
      </div>
      <ErrorBanner error={snapshot.error ?? base.error} />
      {!data ? (
        <Loading />
      ) : (
        <>
          <p className="text-xs break-all text-muted">
            State hash (SHA-256): <code data-testid="state-hash">{data.hash}</code>
          </p>
          <StateTable state={data.state} names={data.factions} previous={base.data?.state} />
          <RelationshipList state={data.state} names={data.factions} />
          <div>
            <h3 className="mb-2 font-medium">Events at tick {data.tick}</h3>
            <ExecutionList executions={data.executions} names={data.factions} empty="No events ran at this tick." />
          </div>
        </>
      )}
    </section>
  );
}

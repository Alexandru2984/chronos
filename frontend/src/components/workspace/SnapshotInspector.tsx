import { useEffect, useState } from 'react';
import { GitBranch, Hash } from 'lucide-react';
import { api } from '../../api/client';
import type { Snapshot, SnapshotMetadata, Timeline } from '../../types/chronos';
import { formatInt, statusBadgeClass } from '../../utils/format';

interface SnapshotInspectorProps {
  timeline: Timeline;
  snapshots: SnapshotMetadata[];
  readOnly: boolean;
  onForkAtTick: (tick: number) => void;
}

export function SnapshotInspector({
  timeline,
  snapshots,
  readOnly,
  onForkAtTick,
}: SnapshotInspectorProps) {
  const [selectedTick, setSelectedTick] = useState(timeline.current_tick);
  const [snapshot, setSnapshot] = useState<Snapshot | null>(null);
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    setSelectedTick(timeline.current_tick);
  }, [timeline.id, timeline.current_tick]);

  useEffect(() => {
    let active = true;
    setLoading(true);
    api
      .getSnapshot(timeline.id, selectedTick)
      .then((res) => {
        if (active) setSnapshot(res.snapshot);
      })
      .catch(() => {
        if (active) setSnapshot(null);
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [timeline.id, selectedTick]);

  return (
    <div className="space-y-5">
      <div className="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h3 className="text-base font-semibold text-slate-900 dark:text-white">
              Historical State Inspector — {timeline.name}
            </h3>
            <p className="text-xs text-slate-500 dark:text-slate-400">
              Scrub through any committed tick from 0 to {timeline.current_tick}.
            </p>
          </div>
          {!readOnly && (
            <button
              type="button"
              onClick={() => onForkAtTick(selectedTick)}
              className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-semibold bg-emerald-600 hover:bg-emerald-700 text-white"
            >
              <GitBranch className="w-3.5 h-3.5" />
              Branch from Tick {selectedTick}
            </button>
          )}
        </div>

        <div className="flex flex-wrap items-center gap-4">
          <input
            type="range"
            aria-label="Inspect tick slider"
            min={0}
            max={timeline.current_tick}
            value={selectedTick}
            onChange={(e) => setSelectedTick(parseInt(e.target.value, 10))}
            className="flex-1 min-w-[200px] accent-cosmos-600"
          />
          <div className="flex items-center gap-2">
            <span className="text-xs text-slate-500">Tick:</span>
            <input
              type="number"
              aria-label="Inspect tick number"
              min={0}
              max={timeline.current_tick}
              value={selectedTick}
              onChange={(e) => {
                const v = Math.max(0, Math.min(timeline.current_tick, parseInt(e.target.value, 10) || 0));
                setSelectedTick(v);
              }}
              className="w-24 rounded-lg border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-2.5 py-1 text-sm font-mono"
            />
          </div>
        </div>

        {snapshot && (
          <div className="flex flex-wrap items-center gap-4 text-xs text-slate-600 dark:text-slate-300 pt-2 border-t border-slate-100 dark:border-slate-800">
            <span className="inline-flex items-center gap-1 font-mono break-all">
              <Hash className="w-3.5 h-3.5 text-cosmos-500 shrink-0" />
              SHA-256: {snapshot.state_hash}
            </span>
            <span className="font-mono">Seed: {snapshot.state.seed}</span>
            <span className="font-mono">Shortages: {snapshot.summary.shortage_count}</span>
            <span className="font-mono">Events Executed: {snapshot.summary.events_executed}</span>
          </div>
        )}
      </div>

      {loading ? (
        <div className="p-8 text-center text-sm text-slate-500">Loading snapshot…</div>
      ) : !snapshot ? (
        <div className="p-8 text-center text-sm text-slate-500">Snapshot unavailable for tick {selectedTick}.</div>
      ) : (
        <div className="grid grid-cols-1 gap-4">
          <div className="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5">
            <h4 className="text-sm font-semibold mb-3">
              Factions at Tick {snapshot.tick} ({snapshot.state.factions.length})
            </h4>
            <div className="overflow-x-auto">
              <table className="w-full text-sm text-left">
                <thead>
                  <tr className="border-b border-slate-200 dark:border-slate-800 text-xs uppercase text-slate-500">
                    <th className="py-2 pr-4">Faction</th>
                    <th className="py-2 px-3 text-right">Population</th>
                    <th className="py-2 px-3 text-right">Food</th>
                    <th className="py-2 px-3 text-right">Energy</th>
                    <th className="py-2 px-3 text-right">Materials</th>
                    <th className="py-2 px-3 text-right">Tech</th>
                    <th className="py-2 pl-3 text-right">Stability</th>
                  </tr>
                </thead>
                <tbody>
                  {snapshot.state.factions.map((f) => (
                    <tr key={f.key} className="border-b border-slate-100 dark:border-slate-800/60">
                      <td className="py-2.5 pr-4">
                        <div className="font-medium text-slate-900 dark:text-white">{f.name}</div>
                        <div className="text-xs font-mono text-slate-500">{f.key}</div>
                      </td>
                      <td className="py-2.5 px-3 text-right font-mono">{formatInt(f.population)}</td>
                      <td className="py-2.5 px-3 text-right font-mono">{formatInt(f.food)}</td>
                      <td className="py-2.5 px-3 text-right font-mono">{formatInt(f.energy)}</td>
                      <td className="py-2.5 px-3 text-right font-mono">{formatInt(f.materials)}</td>
                      <td className="py-2.5 px-3 text-right font-mono">{f.technology}</td>
                      <td className="py-2.5 pl-3 text-right font-mono">{f.stability}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>

          {snapshot.state.relationships.length > 0 && (
            <div className="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5">
              <h4 className="text-sm font-semibold mb-3">
                Diplomatic Matrix at Tick {snapshot.tick}
              </h4>
              <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-3">
                {snapshot.state.relationships.map((rel) => (
                  <div
                    key={`${rel.source_faction_key}-${rel.target_faction_key}`}
                    className="flex items-center justify-between rounded-lg border border-slate-200 dark:border-slate-800 px-3 py-2 text-xs"
                  >
                    <span className="font-mono">
                      {rel.source_faction_key} → {rel.target_faction_key}
                    </span>
                    <div className="flex items-center gap-2">
                      <span className="font-mono font-semibold">{rel.score}</span>
                      <span className={`px-2 py-0.5 rounded-full border capitalize ${statusBadgeClass(rel.status)}`}>
                        {rel.status}
                      </span>
                    </div>
                  </div>
                ))}
              </div>
            </div>
          )}

          <div className="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5">
            <h4 className="text-sm font-semibold mb-2">
              Committed Snapshot Log ({snapshots.length} snapshots)
            </h4>
            <div className="max-h-56 overflow-y-auto">
              <table className="w-full text-xs text-left">
                <thead className="sticky top-0 bg-white dark:bg-slate-900 border-b border-slate-200 dark:border-slate-800 text-slate-500">
                  <tr>
                    <th className="py-2 pr-3">Tick</th>
                    <th className="py-2 px-3 text-right">Total Pop</th>
                    <th className="py-2 px-3 text-right">Food</th>
                    <th className="py-2 px-3 text-right">Energy</th>
                    <th className="py-2 px-3 text-right">Avg Stab</th>
                    <th className="py-2 pl-3">State Hash</th>
                  </tr>
                </thead>
                <tbody>
                  {[...snapshots].reverse().map((m) => (
                    <tr
                      key={m.tick}
                      onClick={() => setSelectedTick(m.tick)}
                      className={`cursor-pointer border-b border-slate-100 dark:border-slate-800/50 hover:bg-slate-50 dark:hover:bg-slate-800/40 ${
                        m.tick === selectedTick ? 'bg-cosmos-500/10' : ''
                      }`}
                    >
                      <td className="py-1.5 pr-3 font-mono font-semibold">t={m.tick}</td>
                      <td className="py-1.5 px-3 text-right font-mono">{formatInt(m.summary.total_population)}</td>
                      <td className="py-1.5 px-3 text-right font-mono">{formatInt(m.summary.total_food)}</td>
                      <td className="py-1.5 px-3 text-right font-mono">{formatInt(m.summary.total_energy)}</td>
                      <td className="py-1.5 px-3 text-right font-mono">{m.summary.avg_stability}</td>
                      <td className="py-1.5 pl-3 font-mono text-slate-500">{m.state_hash.slice(0, 16)}…</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}

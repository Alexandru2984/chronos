import { useEffect, useState } from 'react';
import { useParams } from 'react-router-dom';
import { Eye } from 'lucide-react';
import { api, ApiError } from '../api/client';
import type { Snapshot, SnapshotMetadata, UniverseDetails } from '../types/chronos';
import { TimelineGraph } from '../components/TimelineGraph';
import { SingleTimelineCharts } from '../components/MetricsCharts';
import { formatInt, shortHash } from '../utils/format';

export function SharedUniversePage() {
  const { token = '' } = useParams();
  const [details, setDetails] = useState<UniverseDetails | null>(null);
  const [selectedTlId, setSelectedTlId] = useState('');
  const [snapshots, setSnapshots] = useState<SnapshotMetadata[]>([]);
  const [activeSnap, setActiveSnap] = useState<Snapshot | null>(null);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    let active = true;
    setLoading(true);
    api
      .getSharedUniverse(token)
      .then((res) => {
        if (!active) return;
        setDetails(res);
        const root = res.timelines.find((t) => t.is_root) || res.timelines[0];
        if (root) setSelectedTlId(root.id);
      })
      .catch((err) => {
        if (!active) return;
        setError(err instanceof ApiError ? err.message : 'Shared link not found or revoked');
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [token]);

  useEffect(() => {
    if (!selectedTlId || !token) return;
    api
      .listSharedSnapshots(token, selectedTlId)
      .then((res) => {
        setSnapshots(res.snapshots);
        const latest = res.snapshots[res.snapshots.length - 1];
        if (latest) {
          return api.getSharedSnapshot(token, selectedTlId, latest.tick).then((s) => setActiveSnap(s.snapshot));
        }
        return undefined;
      })
      .catch(() => {});
  }, [token, selectedTlId]);

  if (loading) {
    return <div className="p-12 text-center text-sm text-slate-500">Loading shared universe…</div>;
  }
  if (error || !details) {
    return (
      <div className="max-w-lg mx-auto mt-12 rounded-xl border border-rose-500/30 bg-rose-500/10 p-6 text-center text-sm text-rose-700 dark:text-rose-300">
        {error || 'Universe unavailable.'}
      </div>
    );
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <span className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-full text-xs font-semibold bg-sky-500/15 text-sky-600 dark:text-sky-300 mb-2">
            <Eye className="w-3.5 h-3.5" />
            Read-Only Shared Universe
          </span>
          <h1 className="text-2xl font-bold text-slate-900 dark:text-white">{details.universe.name}</h1>
          <p className="text-sm text-slate-600 dark:text-slate-400">{details.universe.description}</p>
        </div>
        <div className="text-xs font-mono text-slate-500">
          Seed: {details.universe.seed} · Timelines: {details.timelines.length}
        </div>
      </div>

      <TimelineGraph timelines={details.timelines} selectedId={selectedTlId} onSelect={setSelectedTlId} />

      <SingleTimelineCharts snapshots={snapshots} />

      {activeSnap && (
        <div className="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 space-y-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h2 className="text-base font-semibold">
              Latest Committed Snapshot — Tick {activeSnap.tick}
            </h2>
            <span className="font-mono text-xs text-slate-500">SHA-256: {shortHash(activeSnap.state_hash)}</span>
          </div>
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
                {activeSnap.state.factions.map((f) => (
                  <tr key={f.key} className="border-b border-slate-100 dark:border-slate-800/60">
                    <td className="py-2 pr-4 font-medium">{f.name}</td>
                    <td className="py-2 px-3 text-right font-mono">{formatInt(f.population)}</td>
                    <td className="py-2 px-3 text-right font-mono">{formatInt(f.food)}</td>
                    <td className="py-2 px-3 text-right font-mono">{formatInt(f.energy)}</td>
                    <td className="py-2 px-3 text-right font-mono">{formatInt(f.materials)}</td>
                    <td className="py-2 px-3 text-right font-mono">{f.technology}</td>
                    <td className="py-2 pl-3 text-right font-mono">{f.stability}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}
    </div>
  );
}

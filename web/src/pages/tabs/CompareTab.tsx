import { useEffect, useMemo, useState } from 'react';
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
import { api, ApiError } from '../../api/client';
import type { CompareResponse, Timeline } from '../../api/types';
import { Badge, EmptyState, ErrorState, Spinner } from '../../components/ui';

export function CompareTab({ timelines }: { timelines: Timeline[] }) {
  const [selected, setSelected] = useState<string[]>(timelines.slice(0, 2).map((t) => t.id));
  const [tick, setTick] = useState<number | null>(null);
  const [result, setResult] = useState<CompareResponse | null>(null);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(false);

  const chosen = useMemo(() => timelines.filter((t) => selected.includes(t.id)), [timelines, selected]);
  const maxTick = useMemo(
    () => (chosen.length > 0 ? chosen.reduce((acc, t) => Math.min(acc, t.current_tick), Number.MAX_SAFE_INTEGER) : 0),
    [chosen],
  );
  const forkFloor = useMemo(() => chosen.reduce((acc, t) => Math.max(acc, t.fork_tick), 0), [chosen]);
  // The earliest tick at which every selected timeline has a committed state.
  const effectiveTick = tick ?? (chosen.length > 0 ? forkFloor : 0);

  const run = async () => {
    if (selected.length < 2) {
      setError('Select at least two timelines to compare.');
      return;
    }
    setLoading(true);
    setError('');
    try {
      const res = await api.compare(selected, effectiveTick);
      setResult(res);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Comparison failed');
      setResult(null);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    if (selected.length === 0 && timelines.length > 0) {
      setSelected(timelines.slice(0, 2).map((t) => t.id));
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [timelines]);

  useEffect(() => {
    if (selected.length >= 2) {
      void run();
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [selected, effectiveTick]);

  const chartData = useMemo(() => {
    if (!result) return [];
    const ticks = new Set<number>();
    result.series.forEach((s) => s.points.forEach((p) => ticks.add(p.tick)));
    return Array.from(ticks)
      .sort((a, b) => a - b)
      .map((t) => {
        const row: Record<string, number> = { tick: t };
        result.series.forEach((s) => {
          const point = s.points.find((p) => p.tick === t);
          if (point) row[s.timeline_id] = point.total_population;
        });
        return row;
      });
  }, [result]);

  const colors = ['#0ea5e9', '#f59e0b', '#10b981', '#ef4444', '#8b5cf6', '#ec4899', '#14b8a6', '#f97316'];

  const toggle = (id: string) => {
    setSelected((prev) => (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id].slice(-8)));
  };

  return (
    <div className="flex flex-col gap-4">
      <div className="card flex flex-wrap items-end gap-3">
        <div className="min-w-[240px] flex-1">
          <label className="label">Timelines</label>
          <div className="flex flex-wrap gap-2">
            {timelines.map((t) => (
              <label key={t.id} className={`badge cursor-pointer border px-2.5 py-1 ${selected.includes(t.id) ? 'border-accent-500 bg-sky-50 text-sky-700 dark:bg-sky-950/40 dark:text-sky-300' : 'border-slate-300 text-slate-600 dark:border-ink-700 dark:text-slate-300'}`}>
                <input type="checkbox" className="mr-1.5" checked={selected.includes(t.id)} onChange={() => toggle(t.id)} />
                {t.name}
              </label>
            ))}
          </div>
        </div>
        <div>
          <label className="label">Comparison tick</label>
          <input
            type="number"
            aria-label="Comparison tick"
            className="input w-28 font-mono"
            min={0}
            max={maxTick}
            value={effectiveTick}
            onChange={(e) => setTick(Math.max(0, Math.min(maxTick, Number(e.target.value))))}
          />
        </div>
        <button className="btn-primary" onClick={() => void run()} disabled={loading || selected.length < 2}>
          {loading ? 'Comparing…' : 'Compare'}
        </button>
      </div>

      {error ? <ErrorState message={error} /> : null}
      {!result && !loading ? <EmptyState title="No comparison" hint="Select two or more timelines above." /> : null}
      {loading ? <Spinner label="Comparing timelines" /> : null}

      {result ? (
        <>
          <div className="card flex flex-wrap items-center gap-3">
            <h2 className="text-base font-semibold text-slate-900 dark:text-white">Divergence</h2>
            {result.divergence_tick !== null ? (
              <Badge tone="amber">first divergent tick {result.divergence_tick}</Badge>
            ) : (
              <Badge tone="green">identical over the comparable window</Badge>
            )}
            <span className="text-xs text-slate-500 dark:text-slate-400">Compared at tick {result.tick}</span>
          </div>

          <div className="card">
            <h2 className="mb-2 text-base font-semibold text-slate-900 dark:text-white">Population history</h2>
            <div className="h-[280px] w-full">
              <ResponsiveContainer width="100%" height="100%">
                <LineChart data={chartData} margin={{ top: 8, right: 16, bottom: 8, left: 0 }}>
                  <CartesianGrid strokeDasharray="3 3" stroke="#cbd5e1" />
                  <XAxis dataKey="tick" stroke="#64748b" fontSize={12} />
                  <YAxis stroke="#64748b" fontSize={12} />
                  <Tooltip
                    contentStyle={{ background: '#fff', border: '1px solid #e2e8f0', borderRadius: 8 }}
                    labelStyle={{ color: '#0f172a' }}
                  />
                  <Legend />
                  {result.timelines.map((t, i) => (
                    <Line
                      key={t.id}
                      type="monotone"
                      dataKey={t.id}
                      name={t.name}
                      stroke={colors[i % colors.length]}
                      strokeWidth={2}
                      dot={false}
                      connectNulls
                    />
                  ))}
                </LineChart>
              </ResponsiveContainer>
            </div>
          </div>

          <div className="card overflow-x-auto">
            <h2 className="mb-2 text-base font-semibold text-slate-900 dark:text-white">Side-by-side state</h2>
            <table className="w-full min-w-[720px] border-collapse">
              <thead>
                <tr className="border-b border-slate-200 dark:border-ink-800">
                  <th className="th">Faction</th>
                  {result.timelines.map((t) => (
                    <th key={t.id} className="th" colSpan={2}>{t.name}</th>
                  ))}
                </tr>
                <tr className="border-b border-slate-200 dark:border-ink-800">
                  <th className="th"></th>
                  {result.timelines.flatMap((t) => [
                    <th key={`${t.id}-v`} className="th text-xs">value</th>,
                    <th key={`${t.id}-d`} className="th text-xs">Δ / %</th>,
                  ])}
                </tr>
                </thead>
              <tbody>
                {result.entities.map((entity) => (
                  <tr key={entity.faction_id} className="border-b border-slate-100 dark:border-ink-800/60">
                    <td className="td font-medium">{entity.name}</td>
                    {result.timelines.flatMap((t) => {
                      const values = entity.values[t.id];
                      const diff = entity.diffs_from_first?.[t.id];
                      return [
                        <td key={`${t.id}-v`} className="td font-mono text-xs">
                          {values ? `${values.population}/${values.food}/${values.energy}/${values.materials}/${values.technology}/${values.stability}` : '—'}
                        </td>,
                        <td key={`${t.id}-d`} className="td font-mono text-xs">
                          {diff
                            ? `pop ${diff.absolute.population >= 0 ? '+' : ''}${diff.absolute.population} (${diff.percentage.population === null ? 'n/a' : `${diff.percentage.population}%`})`
                            : 'baseline'}
                        </td>,
                      ];
                    })}
                  </tr>
                ))}
              </tbody>
            </table>
            <p className="mt-2 text-xs text-slate-500 dark:text-slate-400">
              Values are population/food/energy/materials/technology/stability. Percentage changes are omitted (n/a) when the baseline is zero.
            </p>
          </div>

          <div className="card">
            <h2 className="mb-2 text-base font-semibold text-slate-900 dark:text-white">Executed events</h2>
            <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
              {result.events.map((group) => {
                const timeline = result.timelines.find((t) => t.id === group.timeline_id);
                return (
                  <div key={group.timeline_id} className="rounded-lg border border-slate-200 p-3 dark:border-ink-700">
                    <h3 className="mb-1 text-sm font-semibold">{timeline?.name ?? group.timeline_id}</h3>
                    {group.events.length === 0 ? (
                      <p className="text-xs text-slate-500">No events executed by tick {result.tick}.</p>
                    ) : (
                      <ul className="flex flex-col gap-1 text-xs">
                        {group.events.map((e, i) => (
                          <li key={i}><span className="font-mono text-slate-500">tick {e.tick}</span> · {e.name}</li>
                        ))}
                      </ul>
                    )}
                  </div>
                );
              })}
            </div>
          </div>
        </>
      ) : null}
    </div>
  );
}

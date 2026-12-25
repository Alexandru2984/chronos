import { useEffect, useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { ArrowLeft, GitCompare } from 'lucide-react';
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
import { api, APIClientError } from '../api/client';
import type { ComparisonResult, MetricDelta, Timeline } from '../types/chronos';
import { Badge, Button, Card, ErrorBanner, LoadingState } from '../components/ui';

const LINE_COLORS = ['#06b6d4', '#f59e0b', '#10b981', '#ec4899', '#8b5cf6'];

function formatDelta(d: MetricDelta) {
  const sign = d.absolute_diff > 0 ? '+' : '';
  const pct = d.percentage_diff === null ? '—' : `${sign}${d.percentage_diff}%`;
  return `${d.compare_value} (${sign}${d.absolute_diff} / ${pct})`;
}

export function ComparePage() {
  const { id: universeId } = useParams<{ id: string }>();
  const [timelines, setTimelines] = useState<Timeline[]>([]);
  const [selectedIds, setSelectedIds] = useState<string[]>([]);
  const [comparison, setComparison] = useState<ComparisonResult | null>(null);
  const [chartMetric, setChartMetric] = useState<
    'total_population' | 'total_food' | 'total_energy' | 'total_materials' | 'avg_stability' | 'avg_technology'
  >('total_population');
  const [loading, setLoading] = useState(true);
  const [comparing, setComparing] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    if (!universeId) return;
    setLoading(true);
    api
      .getUniverse(universeId)
      .then((res) => {
        const list = res.timelines || [];
        setTimelines(list);
        if (list.length >= 2) {
          setSelectedIds([list[0].id, list[1].id]);
        } else if (list.length === 1) {
          setSelectedIds([list[0].id]);
        }
      })
      .catch((err) => setError(err instanceof APIClientError ? err.message : 'Failed to load timelines'))
      .finally(() => setLoading(false));
  }, [universeId]);

  const runCompare = async (ids: string[]) => {
    if (ids.length < 2) {
      setComparison(null);
      return;
    }
    setComparing(true);
    setError('');
    try {
      const res = await api.compareTimelines(ids);
      setComparison(res.comparison);
    } catch (err) {
      setError(err instanceof APIClientError ? err.message : 'Comparison failed');
    } finally {
      setComparing(false);
    }
  };

  useEffect(() => {
    if (selectedIds.length >= 2) {
      void runCompare(selectedIds);
    }
  }, [selectedIds]);

  const toggleSelection = (id: string) => {
    setSelectedIds((prev) => (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]));
  };

  if (loading) return <LoadingState label="Loading timelines for comparison..." />;

  const chartData =
    comparison?.chart_series.map((pt) => {
      const row: Record<string, number> = { tick: pt.tick };
      for (const tl of comparison.timelines) {
        const val = pt.values[tl.timeline_id];
        if (val) {
          row[tl.timeline_id] = val[chartMetric];
        }
      }
      return row;
    }) || [];

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <Link
            to={`/universes/${universeId}`}
            className="inline-flex items-center gap-1 text-xs font-medium text-cyan-600 hover:underline dark:text-cyan-400 mb-1"
          >
            <ArrowLeft className="h-3.5 w-3.5" /> Back to Universe Workspace
          </Link>
          <h1 className="text-2xl font-bold tracking-tight">Timeline Comparison Workspace</h1>
        </div>
        <Button onClick={() => void runCompare(selectedIds)} disabled={selectedIds.length < 2 || comparing}>
          <GitCompare className="h-4 w-4" /> {comparing ? 'Comparing...' : 'Refresh Comparison'}
        </Button>
      </div>

      <ErrorBanner message={error} onDismiss={() => setError('')} />

      <Card className="p-4 space-y-3">
        <h2 className="text-sm font-semibold">Select Timelines to Compare (First selected is baseline)</h2>
        {timelines.length < 2 ? (
          <p className="text-sm text-slate-500">
            Fork at least one child branch in the Universe Workspace to compare alternative outcomes.
          </p>
        ) : (
          <div className="flex flex-wrap gap-2">
            {timelines.map((tl) => {
              const idx = selectedIds.indexOf(tl.id);
              const selected = idx !== -1;
              return (
                <button
                  key={tl.id}
                  type="button"
                  onClick={() => toggleSelection(tl.id)}
                  className={`rounded-lg border px-3 py-1.5 text-xs font-medium transition-colors ${
                    selected
                      ? 'border-cyan-500 bg-cyan-500/15 text-cyan-700 dark:text-cyan-300'
                      : 'border-slate-300 bg-white text-slate-600 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-300'
                  }`}
                >
                  {tl.name} (tick {tl.current_tick})
                  {idx === 0 && ' [Baseline]'}
                </button>
              );
            })}
          </div>
        )}
      </Card>

      {comparison && (
        <div className="space-y-6">
          {/* Divergence Points */}
          <Card className="p-5 space-y-3">
            <h2 className="text-base font-semibold">Divergence Analysis</h2>
            <div className="grid gap-3 sm:grid-cols-2">
              {comparison.divergence_points.map((dp, i) => {
                const tlB = comparison.timelines.find((t) => t.timeline_id === dp.timeline_b);
                return (
                  <div key={i} className="rounded-lg border border-slate-200 p-3 text-xs space-y-1 dark:border-slate-800">
                    <div className="font-semibold text-sm">{tlB?.name || dp.timeline_b}</div>
                    <div className="text-slate-600 dark:text-slate-400">{dp.reason}</div>
                    <div className="flex gap-3 font-mono pt-1">
                      {dp.structural_fork_tick !== undefined && dp.structural_fork_tick !== null && (
                        <Badge tone="cyan">Fork Tick: {dp.structural_fork_tick}</Badge>
                      )}
                      {dp.first_state_diff_tick !== undefined && dp.first_state_diff_tick !== null && (
                        <Badge tone="amber">First State Diff: Tick {dp.first_state_diff_tick}</Badge>
                      )}
                    </div>
                  </div>
                );
              })}
            </div>
          </Card>

          {/* Summary Comparison Table */}
          <Card className="p-5 space-y-3">
            <h2 className="text-base font-semibold">Aggregate Outcome Comparison</h2>
            <div className="overflow-x-auto">
              <table className="w-full text-xs text-left font-mono">
                <thead className="text-slate-500 uppercase border-b border-slate-200 dark:border-slate-800">
                  <tr>
                    <th className="py-2 pr-3 font-sans">Timeline</th>
                    <th className="py-2 px-2">Tick</th>
                    <th className="py-2 px-2">Population</th>
                    <th className="py-2 px-2">Food</th>
                    <th className="py-2 px-2">Energy</th>
                    <th className="py-2 px-2">Materials</th>
                    <th className="py-2 px-2">Avg Tech</th>
                    <th className="py-2 px-2">Avg Stability</th>
                    <th className="py-2 px-2">Events</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-200 dark:divide-slate-800">
                  {comparison.summary_diffs.map((sd, idx) => (
                    <tr key={sd.timeline_id}>
                      <td className="py-2.5 pr-3 font-sans font-semibold">
                        {sd.name} {idx === 0 && <Badge tone="cyan">Baseline</Badge>}
                      </td>
                      <td className="py-2.5 px-2">{formatDelta(sd.current_tick)}</td>
                      <td className="py-2.5 px-2">{formatDelta(sd.population)}</td>
                      <td className="py-2.5 px-2">{formatDelta(sd.food)}</td>
                      <td className="py-2.5 px-2">{formatDelta(sd.energy)}</td>
                      <td className="py-2.5 px-2">{formatDelta(sd.materials)}</td>
                      <td className="py-2.5 px-2">{formatDelta(sd.avg_technology)}</td>
                      <td className="py-2.5 px-2">{formatDelta(sd.avg_stability)}</td>
                      <td className="py-2.5 px-2">{formatDelta(sd.executed_events)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </Card>

          {/* Historical Chart Comparison */}
          <Card className="p-5 space-y-4">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <h2 className="text-base font-semibold">Historical Trajectory Comparison</h2>
              <select
                aria-label="Comparison chart metric"
                value={chartMetric}
                onChange={(e) => setChartMetric(e.target.value as typeof chartMetric)}
                className="rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs dark:border-slate-700 dark:bg-slate-950"
              >
                <option value="total_population">Total Population</option>
                <option value="total_food">Total Food</option>
                <option value="total_energy">Total Energy</option>
                <option value="total_materials">Total Materials</option>
                <option value="avg_stability">Average Stability</option>
                <option value="avg_technology">Average Technology</option>
              </select>
            </div>
            <div className="h-80">
              <ResponsiveContainer width="100%" height="100%">
                <LineChart data={chartData}>
                  <CartesianGrid strokeDasharray="3 3" stroke="#334155" opacity={0.25} />
                  <XAxis dataKey="tick" tick={{ fontSize: 11 }} />
                  <YAxis tick={{ fontSize: 11 }} />
                  <Tooltip />
                  <Legend />
                  {comparison.timelines.map((tl, i) => (
                    <Line
                      key={tl.timeline_id}
                      type="monotone"
                      dataKey={tl.timeline_id}
                      name={tl.name}
                      stroke={LINE_COLORS[i % LINE_COLORS.length]}
                      strokeWidth={2}
                      dot={false}
                    />
                  ))}
                </LineChart>
              </ResponsiveContainer>
            </div>
          </Card>

          {/* Side-by-side Faction State */}
          <Card className="p-5 space-y-3">
            <h2 className="text-base font-semibold">Side-by-Side Entity State</h2>
            <div className="overflow-x-auto">
              <table className="w-full text-xs text-left font-mono">
                <thead className="text-slate-500 uppercase border-b border-slate-200 dark:border-slate-800">
                  <tr>
                    <th className="py-2 pr-3 font-sans">Faction</th>
                    {comparison.timelines.map((tl) => (
                      <th key={tl.timeline_id} className="py-2 px-3 font-sans">
                        {tl.name}
                      </th>
                    ))}
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-200 dark:divide-slate-800">
                  {comparison.faction_comparisons.map((row) => (
                    <tr key={row.stable_key}>
                      <td className="py-2.5 pr-3 font-sans font-semibold">{row.name}</td>
                      {comparison.timelines.map((tl) => {
                        const f = row.by_timeline[tl.timeline_id];
                        return (
                          <td key={tl.timeline_id} className="py-2.5 px-3">
                            {f
                              ? `Pop ${f.population} · Food ${f.food} · Energy ${f.energy} · Mat ${f.materials} · Tech ${f.technology} · Stab ${f.stability}`
                              : '—'}
                          </td>
                        );
                      })}
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </Card>
        </div>
      )}
    </div>
  );
}

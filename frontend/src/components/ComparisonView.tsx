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
import type { ComparePair, CompareResponse, CompareTimelineSummary, MetricDelta } from '../api/types';
import { Badge, Card } from './ui';
import { formatDeltaInt, formatNumber, formatPercent } from '../lib/format';

const palette = ['#6366f1', '#10b981', '#f59e0b', '#8b5cf6', '#ec4899', '#0ea5e9', '#ef4444', '#14b8a6'];
const metricKeys = ['population', 'food', 'energy', 'materials', 'technology', 'stability'] as const;
const metricLabels: Record<string, string> = {
  population: 'Population',
  food: 'Food',
  energy: 'Energy',
  materials: 'Materials',
  technology: 'Technology',
  stability: 'Stability',
  executed_events: 'Executed events',
  current_tick: 'Current tick',
};
const diffRows = ['population', 'food', 'energy', 'materials', 'technology', 'stability', 'executed_events', 'current_tick'];
const chartMetrics: Array<{ key: (typeof metricKeys)[number]; label: string }> = metricKeys.map((key) => ({
  key,
  label: metricLabels[key] ?? key,
}));

function DeltaCell({ delta }: { delta: MetricDelta | undefined }) {
  if (!delta) return <span className="text-slate-400">—</span>;
  const positive = delta.absolute_difference > 0;
  const negative = delta.absolute_difference < 0;
  return (
    <td className="px-3 py-2 text-right font-mono text-xs">
      <div className={`${positive ? 'text-emerald-600 dark:text-emerald-400' : negative ? 'text-rose-600 dark:text-rose-400' : 'text-slate-500'}`}>
        {formatDeltaInt(delta.absolute_difference)}
      </div>
      <div className="text-[11px] text-slate-400">{formatPercent(delta.percentage_difference)}</div>
    </td>
  );
}

function PairComparison({
  pair,
  baseline,
  other,
}: {
  pair: ComparePair;
  baseline: CompareTimelineSummary | undefined;
  other: CompareTimelineSummary | undefined;
}) {
  const renderDiffTable = (title: string, diff: ComparePair['at_compare_tick']) => (
    <div>
      <h4 className="mb-2 text-xs font-semibold uppercase tracking-wide text-slate-400">{title}</h4>
      <div className="overflow-x-auto rounded-lg border">
        <table className="w-full text-left text-sm">
          <thead className="bg-slate-50 text-[11px] uppercase tracking-wide text-slate-400 dark:bg-slate-800/60">
            <tr>
              <th className="px-3 py-2">Metric</th>
              <th className="px-3 py-2 text-right">{baseline?.name ?? 'Baseline'}</th>
              <th className="px-3 py-2 text-right">{other?.name ?? 'Other'}</th>
              <th className="px-3 py-2 text-right">Abs Δ</th>
              <th className="px-3 py-2 text-right">% Δ</th>
            </tr>
          </thead>
          <tbody>
            {diffRows.map((key) => {
              const delta = diff.metrics[key];
              if (!delta) return null;
              return (
                <tr key={key} className="border-t">
                  <td className="px-3 py-2 font-medium text-slate-700 dark:text-slate-200">{metricLabels[key] ?? key}</td>
                  <td className="px-3 py-2 text-right font-mono text-xs">{formatNumber(delta.baseline)}</td>
                  <td className="px-3 py-2 text-right font-mono text-xs">{formatNumber(delta.other)}</td>
                  <td className="px-3 py-2 text-right font-mono text-xs">{formatDeltaInt(delta.absolute_difference)}</td>
                  <td className="px-3 py-2 text-right font-mono text-xs">{formatPercent(delta.percentage_difference)}</td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
    </div>
  );

  return (
    <Card className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-2 text-sm">
          <span className="font-semibold">{baseline?.name ?? pair.baseline_timeline_id.slice(0, 8)}</span>
          <span className="text-slate-400">vs</span>
          <span className="font-semibold">{other?.name ?? pair.timeline_id.slice(0, 8)}</span>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {pair.divergence_tick !== null ? (
            <Badge tone="warning">Diverged at tick {pair.divergence_tick}</Badge>
          ) : (
            <Badge tone="success">Identical canonical history</Badge>
          )}
          <Badge>common events: {pair.at_compare_tick.common_events}</Badge>
        </div>
      </div>

      <div className="grid gap-4 xl:grid-cols-2">
        {renderDiffTable('At comparison tick', pair.at_compare_tick)}
        {renderDiffTable('Current state (each timeline at its own tick)', pair.current)}
      </div>

      <div className="grid gap-4 md:grid-cols-2">
        <div>
          <h4 className="mb-2 text-xs font-semibold uppercase tracking-wide text-slate-400">Executions only in baseline</h4>
          {pair.executions_only_in_baseline.length === 0 ? (
            <p className="text-xs text-slate-500 dark:text-slate-400">None</p>
          ) : (
            <div className="flex flex-wrap gap-1.5">
              {pair.executions_only_in_baseline.map((ex) => (
                <Badge key={`${ex.event_id}-${ex.tick}`} tone="info">
                  {ex.event_id} @ {ex.tick}
                </Badge>
              ))}
            </div>
          )}
        </div>
        <div>
          <h4 className="mb-2 text-xs font-semibold uppercase tracking-wide text-slate-400">Executions only in {other?.name ?? 'other'}</h4>
          {pair.executions_only_in_other.length === 0 ? (
            <p className="text-xs text-slate-500 dark:text-slate-400">None</p>
          ) : (
            <div className="flex flex-wrap gap-1.5">
              {pair.executions_only_in_other.map((ex) => (
                <Badge key={`${ex.event_id}-${ex.tick}`} tone="purple">
                  {ex.event_id} @ {ex.tick}
                </Badge>
              ))}
            </div>
          )}
        </div>
      </div>

      <div>
        <h4 className="mb-2 text-xs font-semibold uppercase tracking-wide text-slate-400">Side-by-side entity state at tick {baseline?.compare_tick ?? other?.compare_tick}</h4>
        <div className="space-y-3">
          {pair.entity_differences.map((ed) => (
            <div key={ed.faction_id} className="rounded-lg border p-3">
              <div className="mb-2 flex flex-wrap items-center gap-2 text-sm">
                <span className="font-semibold">{ed.name_baseline ?? ed.name_other ?? ed.faction_id}</span>
                <Badge tone="info">{ed.faction_id}</Badge>
                {ed.name_baseline && ed.name_other && ed.name_baseline !== ed.name_other && (
                  <span className="text-xs text-slate-400">
                    ({ed.name_baseline} vs {ed.name_other})
                  </span>
                )}
              </div>
              <div className="overflow-x-auto">
                <table className="w-full text-left text-xs">
                  <thead className="text-[11px] uppercase tracking-wide text-slate-400">
                    <tr>
                      <th className="px-2 py-1">Metric</th>
                      <th className="px-2 py-1 text-right">Baseline</th>
                      <th className="px-2 py-1 text-right">Other</th>
                      <th className="px-2 py-1 text-right">Abs Δ</th>
                      <th className="px-2 py-1 text-right">% Δ</th>
                    </tr>
                  </thead>
                  <tbody>
                    {metricKeys.map((key) => {
                      const m = ed.metrics[key];
                      if (!m) return null;
                      return (
                        <tr key={key} className="border-t">
                          <td className="px-2 py-1 font-medium">{metricLabels[key]}</td>
                          <td className="px-2 py-1 text-right font-mono">{formatNumber(m.baseline)}</td>
                          <td className="px-2 py-1 text-right font-mono">{formatNumber(m.other)}</td>
                          <td className="px-2 py-1 text-right font-mono">{formatDeltaInt(m.absolute_difference)}</td>
                          <td className="px-2 py-1 text-right font-mono">{formatPercent(m.percentage_difference)}</td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              </div>
            </div>
          ))}
        </div>
      </div>
    </Card>
  );
}

export function ComparisonView({ result }: { result: CompareResponse }) {
  const byId = new Map(result.timelines.map((t) => [t.timeline_id, t]));
  const colorById = new Map(result.timelines.map((t, i) => [t.timeline_id, palette[i % palette.length] ?? '#6366f1']));

  return (
    <div className="space-y-5">
      <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
        {result.timelines.map((t) => (
          <Card key={t.timeline_id} className="space-y-2">
            <div className="flex items-center justify-between gap-2">
              <h3 className="truncate text-sm font-semibold">{t.name}</h3>
              <Badge tone="info">tick {t.current_tick}</Badge>
            </div>
            <p className="text-[11px] text-slate-400">{t.timeline_id}</p>
            <dl className="grid grid-cols-2 gap-x-3 gap-y-1 text-xs">
              <dt className="text-slate-400">Population</dt>
              <dd className="text-right font-mono">{formatNumber(t.at_compare_tick.metrics.population)}</dd>
              <dt className="text-slate-400">Food</dt>
              <dd className="text-right font-mono">{formatNumber(t.at_compare_tick.metrics.food)}</dd>
              <dt className="text-slate-400">Energy</dt>
              <dd className="text-right font-mono">{formatNumber(t.at_compare_tick.metrics.energy)}</dd>
              <dt className="text-slate-400">Materials</dt>
              <dd className="text-right font-mono">{formatNumber(t.at_compare_tick.metrics.materials)}</dd>
              <dt className="text-slate-400">Technology</dt>
              <dd className="text-right font-mono">{formatNumber(t.at_compare_tick.metrics.technology)}</dd>
              <dt className="text-slate-400">Stability</dt>
              <dd className="text-right font-mono">{formatNumber(t.at_compare_tick.metrics.stability)}</dd>
              <dt className="text-slate-400">Events executed</dt>
              <dd className="text-right font-mono">{t.at_compare_tick.executed_events}</dd>
            </dl>
            <p className="text-[11px] text-slate-400">Metrics at tick {t.compare_tick} · current tick {t.current_tick}</p>
          </Card>
        ))}
      </div>

      {result.divergence_points.length > 0 && (
        <Card>
          <h3 className="text-sm font-semibold">Divergence points</h3>
          <div className="mt-2 flex flex-wrap gap-2">
            {result.divergence_points.map((d, i) => (
              <Badge key={i} tone="warning">
                {byId.get(d.baseline_timeline_id)?.name ?? d.baseline_timeline_id.slice(0, 8)} vs{' '}
                {byId.get(d.timeline_id)?.name ?? d.timeline_id.slice(0, 8)} · first different state at tick {d.tick}
              </Badge>
            ))}
          </div>
        </Card>
      )}

      <div className="grid gap-4 xl:grid-cols-2">
        {chartMetrics.map((metric) => {
          const data = result.series.map((pt) => {
            const row: Record<string, number | null> & { tick: number } = { tick: pt.tick };
            for (const t of result.timelines) {
              row[t.timeline_id] = pt.metrics[t.timeline_id]?.[metric.key] ?? null;
            }
            return row;
          });
          return (
            <Card key={metric.key} className="space-y-2">
              <h3 className="text-sm font-semibold">{metric.label} over time</h3>
              {data.length <= 1 ? (
                <p className="py-8 text-center text-xs text-slate-500 dark:text-slate-400">Not enough history yet.</p>
              ) : (
                <div className="h-56 w-full">
                  <ResponsiveContainer width="100%" height="100%">
                    <LineChart data={data} margin={{ top: 8, right: 16, left: 0, bottom: 0 }}>
                      <CartesianGrid strokeDasharray="3 3" stroke="currentColor" className="text-slate-200 dark:text-slate-800" />
                      <XAxis dataKey="tick" tick={{ fontSize: 11 }} stroke="currentColor" className="text-slate-400" />
                      <YAxis tick={{ fontSize: 11 }} width={60} stroke="currentColor" className="text-slate-400" />
                      <Tooltip
                        contentStyle={{ fontSize: 12, borderRadius: 8, border: '1px solid #cbd5e1', background: '#ffffff', color: '#0f172a' }}
                        formatter={(value: number, name: string) => [formatNumber(value), byId.get(name)?.name ?? name]}
                        labelFormatter={(tick) => `Tick ${tick}`}
                      />
                      <Legend formatter={(name: string) => byId.get(name)?.name ?? name} wrapperStyle={{ fontSize: 11 }} />
                      {result.timelines.map((t) => (
                        <Line
                          key={t.timeline_id}
                          type="monotone"
                          dataKey={t.timeline_id}
                          name={t.timeline_id}
                          stroke={colorById.get(t.timeline_id)}
                          strokeWidth={2}
                          dot={false}
                          connectNulls
                        />
                      ))}
                    </LineChart>
                  </ResponsiveContainer>
                </div>
              )}
            </Card>
          );
        })}
      </div>

      {result.comparisons.map((pair) => (
        <PairComparison
          key={`${pair.baseline_timeline_id}-${pair.timeline_id}`}
          pair={pair}
          baseline={byId.get(pair.baseline_timeline_id)}
          other={byId.get(pair.timeline_id)}
        />
      ))}
    </div>
  );
}

export { DeltaCell };

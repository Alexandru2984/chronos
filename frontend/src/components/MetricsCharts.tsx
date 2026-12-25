import { useState } from 'react';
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
import type { ComparedTimelineData, SnapshotMetadata } from '../types/chronos';
import { formatInt } from '../utils/format';

type MetricKey =
  | 'total_population'
  | 'total_food'
  | 'total_energy'
  | 'total_materials'
  | 'avg_technology'
  | 'avg_stability';

const METRIC_LABELS: Record<MetricKey, string> = {
  total_population: 'Population',
  total_food: 'Food',
  total_energy: 'Energy',
  total_materials: 'Materials',
  avg_technology: 'Avg Technology',
  avg_stability: 'Avg Stability',
};

const SERIES_COLORS = ['#3b66f5', '#10b981', '#f59e0b', '#ec4899', '#8b5cf6', '#06b6d4'];

export function SingleTimelineCharts({ snapshots }: { snapshots: SnapshotMetadata[] }) {
  const data = snapshots.map((s) => ({
    tick: s.tick,
    population: s.summary.total_population,
    food: s.summary.total_food,
    energy: s.summary.total_energy,
    materials: s.summary.total_materials,
    technology: s.summary.avg_technology,
    stability: s.summary.avg_stability,
  }));

  if (data.length === 0) {
    return (
      <div className="p-8 text-center text-sm text-slate-500 dark:text-slate-400">
        No snapshots committed yet.
      </div>
    );
  }

  return (
    <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
      <div className="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4">
        <h4 className="text-sm font-semibold text-slate-800 dark:text-slate-100 mb-3">
          Population &amp; Resources
        </h4>
        <div className="h-64">
          <ResponsiveContainer width="100%" height="100%">
            <LineChart data={data}>
              <CartesianGrid strokeDasharray="3 3" stroke="#334155" opacity={0.25} />
              <XAxis dataKey="tick" stroke="#94a3b8" fontSize={12} />
              <YAxis stroke="#94a3b8" fontSize={12} />
              <Tooltip
                formatter={(val) => formatInt(Number(val))}
                contentStyle={{
                  backgroundColor: '#0f172a',
                  borderColor: '#334155',
                  borderRadius: '0.5rem',
                  color: '#f8fafc',
                }}
              />
              <Legend />
              <Line type="monotone" dataKey="population" name="Population" stroke="#3b66f5" strokeWidth={2} dot={false} />
              <Line type="monotone" dataKey="food" name="Food" stroke="#10b981" strokeWidth={2} dot={false} />
              <Line type="monotone" dataKey="energy" name="Energy" stroke="#f59e0b" strokeWidth={2} dot={false} />
              <Line type="monotone" dataKey="materials" name="Materials" stroke="#8b5cf6" strokeWidth={2} dot={false} />
            </LineChart>
          </ResponsiveContainer>
        </div>
      </div>

      <div className="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4">
        <h4 className="text-sm font-semibold text-slate-800 dark:text-slate-100 mb-3">
          Average Technology &amp; Stability (0–1000)
        </h4>
        <div className="h-64">
          <ResponsiveContainer width="100%" height="100%">
            <LineChart data={data}>
              <CartesianGrid strokeDasharray="3 3" stroke="#334155" opacity={0.25} />
              <XAxis dataKey="tick" stroke="#94a3b8" fontSize={12} />
              <YAxis domain={[0, 1000]} stroke="#94a3b8" fontSize={12} />
              <Tooltip
                formatter={(val) => formatInt(Number(val))}
                contentStyle={{
                  backgroundColor: '#0f172a',
                  borderColor: '#334155',
                  borderRadius: '0.5rem',
                  color: '#f8fafc',
                }}
              />
              <Legend />
              <Line type="monotone" dataKey="technology" name="Technology" stroke="#06b6d4" strokeWidth={2} dot={false} />
              <Line type="monotone" dataKey="stability" name="Stability" stroke="#ec4899" strokeWidth={2} dot={false} />
            </LineChart>
          </ResponsiveContainer>
        </div>
      </div>
    </div>
  );
}

export function ComparisonCharts({ timelines }: { timelines: ComparedTimelineData[] }) {
  const [metric, setMetric] = useState<MetricKey>('total_population');

  const tickSet = new Set<number>();
  for (const tl of timelines) {
    for (const pt of tl.series) {
      tickSet.add(pt.tick);
    }
  }
  const sortedTicks = Array.from(tickSet).sort((a, b) => a - b);

  const byTimelineMap = timelines.map((tl) => {
    const m = new Map<number, number>();
    for (const pt of tl.series) {
      m.set(pt.tick, pt[metric]);
    }
    return { id: tl.timeline_id, name: tl.name, map: m };
  });

  const rows = sortedTicks.map((tick) => {
    const row: Record<string, number> = { tick };
    for (const item of byTimelineMap) {
      const val = item.map.get(tick);
      if (val !== undefined) {
        row[item.id] = val;
      }
    }
    return row;
  });

  return (
    <div className="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4">
      <div className="flex flex-wrap items-center justify-between gap-3 mb-4">
        <h4 className="text-sm font-semibold text-slate-800 dark:text-slate-100">
          Historical Divergence Overlay — {METRIC_LABELS[metric]}
        </h4>
        <div className="flex flex-wrap gap-1.5">
          {(Object.keys(METRIC_LABELS) as MetricKey[]).map((k) => (
            <button
              key={k}
              type="button"
              onClick={() => setMetric(k)}
              className={`px-2.5 py-1 rounded-lg text-xs font-medium transition ${
                metric === k
                  ? 'bg-cosmos-600 text-white'
                  : 'bg-slate-100 dark:bg-slate-800 text-slate-600 dark:text-slate-300 hover:bg-slate-200 dark:hover:bg-slate-700'
              }`}
            >
              {METRIC_LABELS[k]}
            </button>
          ))}
        </div>
      </div>

      <div className="h-72">
        <ResponsiveContainer width="100%" height="100%">
          <LineChart data={rows}>
            <CartesianGrid strokeDasharray="3 3" stroke="#334155" opacity={0.25} />
            <XAxis dataKey="tick" stroke="#94a3b8" fontSize={12} />
            <YAxis stroke="#94a3b8" fontSize={12} />
            <Tooltip
              formatter={(val) => formatInt(Number(val))}
              contentStyle={{
                backgroundColor: '#0f172a',
                borderColor: '#334155',
                borderRadius: '0.5rem',
                color: '#f8fafc',
              }}
            />
            <Legend />
            {timelines.map((tl, idx) => (
              <Line
                key={tl.timeline_id}
                type="monotone"
                dataKey={tl.timeline_id}
                name={tl.name}
                stroke={SERIES_COLORS[idx % SERIES_COLORS.length]}
                strokeWidth={2.25}
                dot={false}
                connectNulls
              />
            ))}
          </LineChart>
        </ResponsiveContainer>
      </div>
    </div>
  );
}

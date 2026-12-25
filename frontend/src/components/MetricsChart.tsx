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
import type { SeriesPoint } from '../types';

const METRICS = [
  { key: 'population', label: 'Population', color: '#2dd4bf' },
  { key: 'food', label: 'Food', color: '#f59e0b' },
  { key: 'energy', label: 'Energy', color: '#38bdf8' },
  { key: 'materials', label: 'Materials', color: '#a78bfa' },
  { key: 'technology', label: 'Technology', color: '#fb7185' },
  { key: 'stability', label: 'Stability', color: '#4ade80' },
] as const;

export function MetricsChart({
  series,
  timelineNames,
  height = 300,
}: {
  series: SeriesPoint[];
  timelineNames?: Record<string, string>;
  height?: number;
}) {
  if (series.length === 0) {
    return <p className="text-sm" style={{ color: 'var(--muted)' }}>No simulation data to chart yet.</p>;
  }
  const ticks = [...new Set(series.map((p) => p.tick))].sort((a, b) => a - b);
  const timelineIds = [...new Set(series.map((p) => p.timeline_id))];
  const byTick = new Map<string, SeriesPoint>();
  for (const p of series) byTick.set(`${p.tick}:${p.timeline_id}`, p);
  const data = ticks.map((tick) => {
    const row: Record<string, number | string> = { tick };
    for (const id of timelineIds) {
      const point = byTick.get(`${tick}:${id}`);
      const suffix = timelineIds.length > 1 ? ` ${timelineNames?.[id] ?? id.slice(0, 6)}` : '';
      for (const m of METRICS) {
        row[`${m.key}${suffix}`] = point ? point[m.key] : 0;
      }
    }
    return row;
  });

  return (
    <div style={{ width: '100%', height }}>
      <ResponsiveContainer width="100%" height="100%">
        <LineChart data={data} margin={{ top: 8, right: 16, bottom: 4, left: 0 }}>
          <CartesianGrid strokeDasharray="3 3" stroke="var(--border)" />
          <XAxis dataKey="tick" stroke="var(--muted)" fontSize={11} />
          <YAxis stroke="var(--muted)" fontSize={11} />
          <Tooltip contentStyle={{ background: 'var(--surface)', border: '1px solid var(--border)', color: 'var(--text)', borderRadius: 8 }} />
          <Legend wrapperStyle={{ fontSize: 11 }} />
          {timelineIds.flatMap((id) => {
            const suffix = timelineIds.length > 1 ? ` ${timelineNames?.[id] ?? id.slice(0, 6)}` : '';
            return METRICS.map((m, i) => (
              <Line
                key={`${id}-${m.key}`}
                type="monotone"
                dataKey={`${m.key}${suffix}`}
                stroke={m.color}
                strokeDasharray={i % 2 === 1 ? '5 3' : undefined}
                strokeWidth={2}
                dot={false}
                name={`${m.label}${suffix}`}
              />
            ));
          })}
        </LineChart>
      </ResponsiveContainer>
    </div>
  );
}

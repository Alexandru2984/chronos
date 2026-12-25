import { useState } from 'react';
import { Bar, BarChart, CartesianGrid, Line, LineChart, ResponsiveContainer, Text, Tooltip, XAxis, YAxis } from 'recharts';
import { formatCompact, formatNumber } from '../lib/format';
import { Button } from './ui';

/** Fixed categorical order, validated for both themes. Colour follows the entity. */
export const seriesColor = (index: number) => `var(--series-${(index % 8) + 1})`;
export const MAX_SERIES = 8;

export interface Series {
  key: string;
  label: string;
  color: string;
}

export type Row = Record<string, number | string | null>;

function Legend({ series, mark }: { series: Series[]; mark: 'line' | 'box' }) {
  if (series.length < 2) return null;
  return (
    <ul aria-label="Legend" className="mb-2 flex flex-wrap gap-x-4 gap-y-1 text-xs">
      {series.map((s) => (
        <li key={s.key} className="flex items-center gap-1.5">
          <span aria-hidden="true" className={mark === 'line' ? 'h-0.5 w-4' : 'size-2.5 rounded-sm'} style={{ background: s.color }} />
          {s.label}
        </li>
      ))}
    </ul>
  );
}

interface TooltipContentProps {
  active?: boolean;
  label?: string | number;
  payload?: readonly { dataKey?: unknown; value?: unknown }[];
  series: Series[];
  title: (label: string | number) => string;
}

// Text uses ink colours; the mark beside it carries series identity.
function TooltipContent({ active, label, payload, series, title }: TooltipContentProps) {
  if (!active || !payload?.length) return null;
  return (
    <div className="rounded-md border border-line bg-surface p-2 text-xs shadow-md">
      <p className="mb-1 font-medium">{title(label ?? '')}</p>
      {series.map((s) => {
        const entry = payload.find((p) => p.dataKey === s.key);
        if (typeof entry?.value !== 'number') return null;
        return (
          <p key={s.key} className="flex items-center gap-1.5 tabular-nums">
            <span aria-hidden="true" className="h-0.5 w-3" style={{ background: s.color }} />
            <span className="text-muted">{s.label}</span>
            <span className="ml-auto pl-3 font-medium">{formatNumber(entry.value)}</span>
          </p>
        );
      })}
    </div>
  );
}

function DataTable({ rows, series, xKey, xLabel, caption }: { rows: Row[]; series: Series[]; xKey: string; xLabel: string; caption: string }) {
  return (
    <div className="mt-2 max-h-64 overflow-auto">
      <table className="data-table">
        <caption className="sr-only">{caption}</caption>
        <thead>
          <tr>
            <th scope="col">{xLabel}</th>
            {series.map((s) => (
              <th key={s.key} scope="col">
                {s.label}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((row) => (
            <tr key={String(row[xKey])}>
              <th scope="row">{row[xKey]}</th>
              {series.map((s) => {
                const value = row[s.key];
                return <td key={s.key}>{typeof value === 'number' ? formatNumber(value) : '—'}</td>;
              })}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

const axisTick = { fill: 'var(--muted)', fontSize: 12 };

interface ChartProps {
  title: string;
  rows: Row[];
  series: Series[];
}

function Figure({ title, rows, series, xKey, xLabel, mark, children }: ChartProps & { xKey: string; xLabel: string; mark: 'line' | 'box'; children: React.ReactElement }) {
  const [table, setTable] = useState(false);
  return (
    <figure className="m-0">
      <figcaption className="mb-2 flex flex-wrap items-center justify-between gap-2">
        <span className="font-medium">{title}</span>
        <Button small variant="ghost" aria-pressed={table} onClick={() => setTable(!table)}>
          {table ? 'Hide data' : 'Show data'}
        </Button>
      </figcaption>
      <Legend series={series} mark={mark} />
      <div className="h-64 w-full" role="img" aria-label={`${title}. ${series.map((s) => s.label).join(', ')}. Use Show data for the values.`}>
        <ResponsiveContainer width="100%" height="100%" initialDimension={{ width: 600, height: 256 }}>
          {children}
        </ResponsiveContainer>
      </div>
      {table && <DataTable rows={rows} series={series} xKey={xKey} xLabel={xLabel} caption={title} />}
    </figure>
  );
}

/** One measure over ticks, on a single axis. */
export function HistoryChart({ title, rows, series }: ChartProps) {
  return (
    <Figure title={title} rows={rows} series={series} xKey="tick" xLabel="Tick" mark="line">
      <LineChart data={rows} margin={{ top: 8, right: 16, bottom: 0, left: 0 }}>
        <CartesianGrid stroke="var(--grid)" vertical={false} />
        <XAxis dataKey="tick" type="number" domain={['dataMin', 'dataMax']} allowDecimals={false} tick={axisTick} stroke="var(--axis)" />
        <YAxis tickFormatter={formatCompact} tick={axisTick} stroke="var(--axis)" width={56} />
        <Tooltip cursor={{ stroke: 'var(--axis)' }} content={<TooltipContent series={series} title={(l) => `Tick ${l}`} />} />
        {series.map((s) => (
          <Line key={s.key} dataKey={s.key} name={s.label} stroke={s.color} strokeWidth={2} dot={rows.length < 2} activeDot={{ r: 4 }} isAnimationActive={false} connectNulls={false} />
        ))}
      </LineChart>
    </Figure>
  );
}

/** Grouped columns comparing series per category. */
/** Every category is labelled; long names wrap within their band. */
function CategoryTick(props: { x?: number; y?: number; width?: number; visibleTicksCount?: number; payload?: { value: string } }) {
  const { x = 0, y = 0, width = 0, visibleTicksCount = 1, payload } = props;
  return (
    <Text x={x} y={y} width={width / visibleTicksCount - 8} textAnchor="middle" verticalAnchor="start" maxLines={2} fill="var(--muted)" fontSize={12}>
      {payload?.value ?? ''}
    </Text>
  );
}

export function GroupedBarChart({ title, rows, series }: ChartProps) {
  return (
    <Figure title={title} rows={rows} series={series} xKey="category" xLabel="Faction" mark="box">
      <BarChart data={rows} margin={{ top: 8, right: 16, bottom: 0, left: 0 }} barGap={2}>
        <CartesianGrid stroke="var(--grid)" vertical={false} />
        <XAxis dataKey="category" interval={0} height={44} tick={<CategoryTick />} stroke="var(--axis)" />
        <YAxis tickFormatter={formatCompact} tick={axisTick} stroke="var(--axis)" width={56} />
        <Tooltip cursor={{ fill: 'var(--surface-2)' }} content={<TooltipContent series={series} title={(l) => String(l)} />} />
        {series.map((s) => (
          <Bar key={s.key} dataKey={s.key} name={s.label} fill={s.color} maxBarSize={24} radius={[4, 4, 0, 0]} isAnimationActive={false} />
        ))}
      </BarChart>
    </Figure>
  );
}

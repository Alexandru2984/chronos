import { useState } from 'react';
import { Link, useParams, useSearchParams } from 'react-router-dom';
import { api } from '../api/client';
import type { Comparison, Divergence, MetricRow, Timeline, Universe } from '../api/types';
import { GroupedBarChart, HistoryChart, seriesColor, type Row, type Series } from '../components/Charts';
import { ExecutionList, FACTION_METRICS, factionName, type FactionMetric } from '../components/StateView';
import { Badge, EmptyState, ErrorBanner, IntField, Loading, PageHeader, SelectField } from '../components/ui';
import { PARAM_INFO } from '../lib/definition';
import { formatNumber, formatPercent, formatSigned, titleCase } from '../lib/format';
import { useLoad } from '../lib/useLoad';

const MAX = 6;

function MetricTable({ caption, rows, names }: { caption: string; rows: MetricRow[]; names: string[] }) {
  return (
    <div className="card overflow-x-auto p-0 sm:p-0">
      <table className="data-table">
        <caption className="px-3 py-2 text-left font-medium">{caption}</caption>
        <thead>
          <tr>
            <th scope="col">Measure</th>
            {names.map((name, i) => (
              <th key={i} scope="col">
                <span aria-hidden="true" className="mr-1.5 inline-block size-2.5 rounded-sm" style={{ background: seriesColor(i) }} />
                {name}
                {i === 0 ? ' (baseline)' : ''}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((row) => (
            <tr key={row.metric}>
              <th scope="row">{titleCase(row.metric)}</th>
              {row.values.map((value, i) => (
                <td key={i}>
                  {value === null ? '—' : formatNumber(value)}
                  {i > 0 && value !== null && row.absolute[i] !== null && (
                    <span className="ml-1.5 text-xs text-muted">
                      {formatSigned(row.absolute[i]!)} ({formatPercent(row.percent[i] ?? null)})
                    </span>
                  )}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function DivergenceCard({ divergence: d, name, baseline, names }: { divergence: Divergence; name: string; baseline: string; names: Comparison['factions'] }) {
  const lists: [string, string[]][] = [
    [`Events only in ${name}`, d.eventsOnlyOther],
    [`Events only in ${baseline}`, d.eventsOnlyBaseline],
    [`Rules only in ${name}`, d.rulesOnlyOther],
    [`Rules only in ${baseline}`, d.rulesOnlyBaseline],
    ['Rules changed', d.rulesChanged],
  ];
  return (
    <article className="card space-y-2" aria-label={`Divergence of ${name}`}>
      <h3 className="font-semibold">
        {name} vs {baseline}
      </h3>
      <p className="text-sm">
        {d.lineageForkTick !== null ? `Shared lineage up to tick ${d.lineageForkTick}. ` : 'No shared lineage. '}
        {d.firstDivergentTick === null ? (
          <strong>Identical over the common history.</strong>
        ) : (
          <strong>States first differ at tick {d.firstDivergentTick}.</strong>
        )}
      </p>
      <ul className="space-y-1 text-sm">
        {d.paramChanges.map((p) => (
          <li key={p.parameter}>
            {PARAM_INFO[p.parameter as keyof typeof PARAM_INFO]?.label ?? p.parameter}: {p.baseline} → {p.other}
          </li>
        ))}
        {d.seedChanged && <li>Different random seed.</li>}
        {lists
          .filter(([, items]) => items.length > 0)
          .map(([label, items]) => (
            <li key={label}>
              {label}: <span className="text-muted">{items.join(', ')}</span>
            </li>
          ))}
      </ul>
      {d.firstDivergentTick !== null && (
        <div className="grid gap-3 md:grid-cols-2">
          <div>
            <p className="mb-1 text-sm font-medium">
              Only in {name} at tick {d.firstDivergentTick}
            </p>
            <ExecutionList executions={d.otherEvents} names={names} empty="No distinct events." />
          </div>
          <div>
            <p className="mb-1 text-sm font-medium">
              Only in {baseline} at tick {d.firstDivergentTick}
            </p>
            <ExecutionList executions={d.baselineEvents} names={names} empty="No distinct events." />
          </div>
        </div>
      )}
    </article>
  );
}

/** Merges per-timeline series on tick; missing ticks stay empty. */
export function mergeSeries(comparison: Comparison, metric: FactionMetric): Row[] {
  const rows = new Map<number, Row>();
  comparison.timelines.forEach((c, i) => {
    for (const point of c.series) {
      const row = rows.get(point.tick) ?? { tick: point.tick };
      row[`t${i}`] = point.totals[metric];
      rows.set(point.tick, row);
    }
  });
  return [...rows.values()].sort((a, b) => Number(a.tick) - Number(b.tick));
}

export function ComparisonResult({ comparison }: { comparison: Comparison }) {
  const [metric, setMetric] = useState<FactionMetric>('population');
  const names = comparison.timelines.map((c) => c.timeline.name);
  const series: Series[] = names.map((label, i) => ({ key: `t${i}`, label, color: seriesColor(i) }));
  const factionKeys = Object.keys(comparison.factions).sort();
  const totals = comparison.metrics.filter((m) => m.faction === '');
  const bars: Row[] = factionKeys.map((key) => {
    const row: Row = { category: factionName(comparison.factions, key) };
    const values = comparison.metrics.find((m) => m.faction === key && m.metric === metric)?.values ?? [];
    values.forEach((v, i) => (row[`t${i}`] = v));
    return row;
  });

  return (
    <div className="space-y-5">
      <MetricTable caption="Totals and activity" rows={totals} names={names} />

      <section className="card space-y-4" aria-label="Comparison charts">
        <SelectField label="Chart measure" value={metric} onChange={(e) => setMetric(e.target.value as FactionMetric)} wrapperClassName="w-44">
          {FACTION_METRICS.map((m) => (
            <option key={m} value={m}>
              {m}
            </option>
          ))}
        </SelectField>
        <HistoryChart
          title={`${metric === 'technology' || metric === 'stability' ? 'Mean' : 'Total'} ${metric} over time`}
          rows={mergeSeries(comparison, metric)}
          series={series}
        />
        {factionKeys.length > 0 && <GroupedBarChart title={`${titleCase(metric)} by faction at the compared tick`} rows={bars} series={series} />}
      </section>

      <section className="space-y-3" aria-labelledby="divergence-heading">
        <h2 id="divergence-heading" className="text-lg font-semibold">
          Where histories diverge
        </h2>
        {comparison.divergences.map((d) => (
          <DivergenceCard
            key={d.timelineId}
            divergence={d}
            baseline={names[0]!}
            name={comparison.timelines.find((c) => c.timeline.id === d.timelineId)?.timeline.name ?? ''}
            names={comparison.factions}
          />
        ))}
      </section>

      <section className="space-y-3" aria-labelledby="factions-heading">
        <h2 id="factions-heading" className="text-lg font-semibold">
          Side by side by faction
        </h2>
        {factionKeys.map((key) => (
          <MetricTable key={key} caption={factionName(comparison.factions, key)} names={names} rows={comparison.metrics.filter((m) => m.faction === key)} />
        ))}
      </section>

      <section className="space-y-3" aria-labelledby="events-heading">
        <h2 id="events-heading" className="text-lg font-semibold">
          Executed events
        </h2>
        <div className="grid gap-3 md:grid-cols-2">
          {comparison.timelines.map((c) => (
            <div key={c.timeline.id} className="card">
              <h3 className="mb-2 flex items-center gap-2 font-medium">
                {c.timeline.name} <Badge>{c.executionCount}</Badge>
              </h3>
              <div className="max-h-80 overflow-y-auto">
                <ExecutionList executions={c.executions} names={comparison.factions} empty="No events up to this tick." />
              </div>
            </div>
          ))}
        </div>
      </section>
    </div>
  );
}

export default function ComparePage() {
  const { id = '' } = useParams();
  const [query, setQuery] = useSearchParams();
  const [tickText, setTick] = useState<number>();
  const universe = useLoad(`universe:${id}`, (signal) => api.get<Universe>(`/universes/${id}`, signal));
  const timelines = useLoad(`timelines:${id}`, async (signal) => (await api.get<{ timelines: Timeline[] }>(`/universes/${id}/timelines`, signal)).timelines);

  const known = new Set(timelines.data?.map((t) => t.id));
  const selected = (query.get('ids') ?? '').split(',').filter((x) => known.has(x)).slice(0, MAX);
  const select = (ids: string[]) => setQuery(ids.length ? { ids: ids.join(',') } : {}, { replace: true });
  const toggle = (timelineId: string) =>
    select(selected.includes(timelineId) ? selected.filter((x) => x !== timelineId) : [...selected, timelineId]);

  const key = selected.length >= 2 ? `compare:${selected.join()}:${tickText ?? ''}` : 'compare:none';
  const comparison = useLoad(key, async () =>
    selected.length >= 2
      ? api.post<Comparison>('/compare', { timelineIds: selected, ...(tickText !== undefined ? { tick: tickText } : {}) })
      : undefined,
  );

  if (universe.error ?? timelines.error) return <ErrorBanner error={universe.error ?? timelines.error} />;
  if (!universe.data || !timelines.data) return <Loading />;
  const maxTick = Math.max(0, ...timelines.data.map((t) => t.currentTick));

  return (
    <>
      <nav aria-label="Breadcrumb" className="mb-2 text-sm">
        <Link className="text-accent underline" to={`/universes/${id}`}>
          {universe.data.name}
        </Link>
      </nav>
      <PageHeader title="Compare timelines">Choose two to six. The first one selected is the baseline.</PageHeader>
      <div className="card mb-5 space-y-3">
        <fieldset>
          <legend className="mb-2 text-sm font-medium">Timelines</legend>
          <div className="flex flex-wrap gap-2">
            {timelines.data.map((t) => {
              const position = selected.indexOf(t.id);
              return (
                <label key={t.id} className={`flex cursor-pointer items-center gap-2 rounded-md border px-3 py-1.5 text-sm ${position >= 0 ? 'border-accent bg-accent-soft' : 'border-line'}`}>
                  <input type="checkbox" checked={position >= 0} disabled={position < 0 && selected.length >= MAX} onChange={() => toggle(t.id)} />
                  {t.name} <span className="text-muted">tick {t.currentTick}</span>
                  {position === 0 && <Badge tone="accent">baseline</Badge>}
                </label>
              );
            })}
          </div>
        </fieldset>
        <div className="flex flex-wrap items-end gap-3">
          <label className="flex items-center gap-2 text-sm">
            <input type="checkbox" checked={tickText !== undefined} onChange={(e) => setTick(e.target.checked ? maxTick : undefined)} />
            Compare at a specific tick
          </label>
          {tickText !== undefined && <IntField label="Tick" max={maxTick} value={tickText} onChange={(v) => setTick(Math.max(0, v))} wrapperClassName="w-28" />}
        </div>
      </div>
      <ErrorBanner error={comparison.error} onRetry={comparison.reload} />
      {selected.length < 2 ? (
        <EmptyState title="Select at least two timelines">{timelines.data.length < 2 && 'Branch a timeline first to have something to compare.'}</EmptyState>
      ) : comparison.data ? (
        <ComparisonResult comparison={comparison.data} />
      ) : (
        !comparison.error && <Loading label="Comparing…" />
      )}
    </>
  );
}

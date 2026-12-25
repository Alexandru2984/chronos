import type { Execution, FactionMeta, FactionState, State } from '../api/types';
import { formatNumber, formatSigned } from '../lib/format';
import { Badge, EmptyState } from './ui';

export const FACTION_METRICS = ['population', 'food', 'energy', 'materials', 'technology', 'stability'] as const;
export type FactionMetric = (typeof FACTION_METRICS)[number];

type Names = Record<string, FactionMeta>;
export const factionName = (names: Names, key: string) => names[key]?.name ?? key;

/** Faction values of a state, with differences from another state if given. */
export function StateTable({ state, names, previous }: { state: State; names: Names; previous?: State | undefined }) {
  if (state.factions.length === 0) return <EmptyState title="This universe has no factions" />;
  const before = new Map<string, FactionState>(previous?.factions.map((f) => [f.key, f]));
  return (
    <div className="overflow-x-auto">
      <table className="data-table">
        <caption className="sr-only">
          State at tick {state.tick}
          {previous ? ` compared with tick ${previous.tick}` : ''}
        </caption>
        <thead>
          <tr>
            <th scope="col">Faction</th>
            {FACTION_METRICS.map((m) => (
              <th key={m} scope="col" className="capitalize">
                {m}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {state.factions.map((f) => (
            <tr key={f.key}>
              <th scope="row">{factionName(names, f.key)}</th>
              {FACTION_METRICS.map((metric) => {
                const old = before.get(f.key)?.[metric];
                const diff = old === undefined ? 0 : f[metric] - old;
                return (
                  <td key={metric} data-testid={`${f.key}-${metric}`}>
                    {formatNumber(f[metric])}
                    {diff !== 0 && <span className={`ml-1.5 text-xs ${diff > 0 ? 'text-good' : 'text-danger'}`}>{formatSigned(diff)}</span>}
                  </td>
                );
              })}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

export function RelationshipList({ state, names }: { state: State; names: Names }) {
  if (state.relationships.length === 0) return <p className="text-sm text-muted">No diplomatic relationships.</p>;
  return (
    <ul className="flex flex-wrap gap-2 text-sm">
      {state.relationships.map((r) => (
        <li key={`${r.source}>${r.target}`} className="rounded-md border border-line px-2 py-1">
          {factionName(names, r.source)} → {factionName(names, r.target)}{' '}
          <Badge tone={r.status === 'hostile' ? 'danger' : r.status === 'cooperative' ? 'good' : 'neutral'}>
            {r.status} {formatSigned(r.score)}
          </Badge>
        </li>
      ))}
    </ul>
  );
}

export function ExecutionList({ executions, names, empty }: { executions: Execution[]; names: Names; empty: string }) {
  if (executions.length === 0) return <p className="text-sm text-muted">{empty}</p>;
  return (
    <ul className="space-y-2 text-sm">
      {executions.map((x) => (
        <li key={`${x.tick}-${x.eventId}`} className="rounded-md border border-line p-2">
          <p className="flex flex-wrap items-center gap-2">
            <span className="font-medium">{x.name}</span>
            <Badge>tick {x.tick}</Badge>
            <Badge>{x.kind}</Badge>
          </p>
          <p className="text-muted">
            {x.changes
              .slice(0, 8)
              .map((c) => {
                const who = c.source ? `${factionName(names, c.source)} → ${factionName(names, c.target ?? '')}` : factionName(names, c.faction ?? '');
                return `${who} ${c.field} ${formatNumber(c.before)} → ${formatNumber(c.after)}`;
              })
              .join(' · ')}
            {x.changes.length > 8 ? ` · and ${x.changes.length - 8} more` : ''}
          </p>
        </li>
      ))}
    </ul>
  );
}

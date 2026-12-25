import type { Condition, ConditionField, Operator } from '../api/types';
import { Button, IntField, SelectField } from './ui';

export interface FactionOption {
  key: string;
  name: string;
}

const FIELDS: ConditionField[] = ['population', 'food', 'energy', 'materials', 'technology', 'stability', 'relationship', 'tick'];

export const OPERATORS: Record<Operator, string> = { gt: '>', gte: '≥', lt: '<', lte: '≤', eq: '=', ne: '≠' };

export const newComparison = (faction?: string): Condition => ({
  field: 'food',
  operator: 'lt',
  value: 100,
  ...(faction ? { faction } : {}),
});

/** Renders a predicate as readable text. */
export function describeCondition(c: Condition, names: Record<string, string> = {}): string {
  const group = c.and ?? c.or;
  if (group) return `(${group.map((child) => describeCondition(child, names)).join(c.and ? ' AND ' : ' OR ')})`;
  const who = c.faction ? (names[c.faction] ?? c.faction) : '';
  const subject =
    c.field === 'tick'
      ? 'tick'
      : c.field === 'relationship'
        ? `relationship ${who || 'own'} → ${names[c.target ?? ''] ?? c.target}`
        : `${who ? `${who} ` : ''}${c.field}`;
  return `${subject} ${OPERATORS[c.operator ?? 'eq']} ${c.value ?? 0}`;
}

interface Props {
  value: Condition;
  onChange: (value: Condition) => void;
  factions: FactionOption[];
  /** Event conditions name a faction; rule conditions may mean "the affected one". */
  requireFaction: boolean;
  depth?: number;
}

export function ConditionBuilder({ value, onChange, factions, requireFaction, depth = 1 }: Props) {
  const kind = value.and ? 'and' : value.or ? 'or' : 'compare';
  const first = requireFaction ? factions[0]?.key : undefined;

  const changeKind = (next: string) => {
    if (next === 'compare') onChange((value.and ?? value.or)?.[0] ?? newComparison(first));
    else onChange({ [next]: value.and ?? value.or ?? [value] } as Condition);
  };
  const changeField = (field: ConditionField) => {
    const next: Condition = { field, operator: value.operator ?? 'lt', value: value.value ?? 0 };
    if (field !== 'tick') {
      const faction = value.faction ?? first;
      if (faction) next.faction = faction;
    }
    if (field === 'relationship') next.target = value.target ?? factions.find((f) => f.key !== next.faction)?.key ?? '';
    onChange(next);
  };
  const factionOptions = factions.map((f) => (
    <option key={f.key} value={f.key}>
      {f.name}
    </option>
  ));

  return (
    <div className="space-y-2 rounded-md border border-line p-2">
      <SelectField label="Condition type" value={kind} onChange={(e) => changeKind(e.target.value)} wrapperClassName="max-w-52">
        <option value="compare">Comparison</option>
        <option value="and" disabled={depth >= 5}>
          All of (AND)
        </option>
        <option value="or" disabled={depth >= 5}>
          Any of (OR)
        </option>
      </SelectField>
      {kind === 'compare' ? (
        <div className="grid gap-2 sm:grid-cols-[repeat(auto-fit,minmax(8rem,1fr))]">
          <SelectField label="Value of" value={value.field} onChange={(e) => changeField(e.target.value as ConditionField)}>
            {FIELDS.map((field) => (
              <option key={field} value={field}>
                {field}
              </option>
            ))}
          </SelectField>
          {value.field !== 'tick' && (
            <SelectField
              label="Faction"
              value={value.faction ?? ''}
              onChange={(e) => {
                const { faction: _previous, ...rest } = value;
                onChange(e.target.value ? { ...rest, faction: e.target.value } : rest);
              }}
            >
              {!requireFaction && <option value="">The affected faction</option>}
              {factionOptions}
            </SelectField>
          )}
          {value.field === 'relationship' && (
            <SelectField label="Toward" value={value.target ?? ''} onChange={(e) => onChange({ ...value, target: e.target.value })}>
              {factionOptions}
            </SelectField>
          )}
          <SelectField label="Operator" value={value.operator} onChange={(e) => onChange({ ...value, operator: e.target.value as Operator })}>
            {Object.entries(OPERATORS).map(([op, symbol]) => (
              <option key={op} value={op}>
                {symbol}
              </option>
            ))}
          </SelectField>
          <IntField label="Compare with" min={-1e15} value={value.value ?? 0} onChange={(v) => onChange({ ...value, value: v })} />
        </div>
      ) : (
        <div className="space-y-2 pl-3">
          {(value[kind] ?? []).map((child, index, all) => (
            <div key={index}>
              <ConditionBuilder
                value={child}
                factions={factions}
                requireFaction={requireFaction}
                depth={depth + 1}
                onChange={(next) => onChange({ [kind]: all.map((c, i) => (i === index ? next : c)) })}
              />
              {all.length > 1 && (
                <Button small variant="ghost" onClick={() => onChange({ [kind]: all.filter((_, i) => i !== index) })}>
                  Remove condition
                </Button>
              )}
            </div>
          ))}
          <Button small onClick={() => onChange({ [kind]: [...(value[kind] ?? []), newComparison(first)] })}>
            Add condition
          </Button>
        </div>
      )}
    </div>
  );
}

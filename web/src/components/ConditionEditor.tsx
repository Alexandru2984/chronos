import type { Condition, ConditionField, ConditionOperator, FactionConfig } from '../api/types';

const fields: Array<{ value: ConditionField; label: string; needsFaction: boolean; needsTarget?: boolean }> = [
  { value: 'population', label: 'Population', needsFaction: true },
  { value: 'food', label: 'Food', needsFaction: true },
  { value: 'energy', label: 'Energy', needsFaction: true },
  { value: 'materials', label: 'Materials', needsFaction: true },
  { value: 'technology', label: 'Technology', needsFaction: true },
  { value: 'stability', label: 'Stability', needsFaction: true },
  { value: 'relationship_score', label: 'Relationship score', needsFaction: true, needsTarget: true },
  { value: 'tick', label: 'Tick', needsFaction: false },
];

const operators: Array<{ value: ConditionOperator; label: string }> = [
  { value: 'gt', label: 'greater than' },
  { value: 'gte', label: 'greater than or equal' },
  { value: 'lt', label: 'less than' },
  { value: 'lte', label: 'less than or equal' },
  { value: 'eq', label: 'equal' },
  { value: 'neq', label: 'not equal' },
];

export function ConditionEditor({
  condition,
  factions,
  onChange,
  onRemove,
}: {
  condition: Condition;
  factions: FactionConfig[];
  onChange: (next: Condition) => void;
  onRemove: () => void;
}) {
  const meta = fields.find((f) => f.value === condition.field) ?? fields[0];
  return (
    <div className="flex flex-wrap items-end gap-2 rounded-lg border border-slate-200 p-2 dark:border-ink-700">
      <div>
        <label className="label">Field</label>
        <select className="input" value={condition.field} onChange={(e) => onChange({ ...condition, field: e.target.value as ConditionField })}>
          {fields.map((f) => <option key={f.value} value={f.value}>{f.label}</option>)}
        </select>
      </div>
      {meta.needsFaction ? (
        <div>
          <label className="label">Source faction</label>
          <select
            className="input"
            value={condition.faction_id ?? ''}
            onChange={(e) => onChange({ ...condition, faction_id: e.target.value })}
          >
            <option value="">—</option>
            {factions.map((f) => <option key={f.id} value={f.id}>{f.name || f.id}</option>)}
          </select>
        </div>
      ) : null}
      {meta.needsTarget ? (
        <div>
          <label className="label">Target faction</label>
          <select
            className="input"
            value={condition.target_faction_id ?? ''}
            onChange={(e) => onChange({ ...condition, target_faction_id: e.target.value })}
          >
            <option value="">—</option>
            {factions.map((f) => <option key={f.id} value={f.id}>{f.name || f.id}</option>)}
          </select>
        </div>
      ) : null}
      <div>
        <label className="label">Operator</label>
        <select className="input" value={condition.operator} onChange={(e) => onChange({ ...condition, operator: e.target.value as ConditionOperator })}>
          {operators.map((o) => <option key={o.value} value={o.value}>{o.label}</option>)}
        </select>
      </div>
      <div>
        <label className="label">Value</label>
        <input
          type="number"
          className="input w-28 font-mono"
          value={condition.value}
          onChange={(e) => onChange({ ...condition, value: Number(e.target.value) })}
        />
      </div>
      <button type="button" className="btn-ghost px-2 py-1 text-xs text-rose-600 dark:text-rose-400" onClick={onRemove}>
        Remove
      </button>
    </div>
  );
}

import { Plus, Trash2 } from 'lucide-react';
import type { Condition, ConditionField, ConditionOp } from '../types/chronos';

interface ConditionBuilderProps {
  value: Condition;
  onChange: (c: Condition) => void;
  factionKeys: string[];
}

const FIELDS: Array<{ value: ConditionField; label: string }> = [
  { value: 'population', label: 'Population' },
  { value: 'food', label: 'Food' },
  { value: 'energy', label: 'Energy' },
  { value: 'materials', label: 'Materials' },
  { value: 'technology', label: 'Technology (0-1000)' },
  { value: 'stability', label: 'Stability (0-1000)' },
  { value: 'tick', label: 'Current Tick' },
  { value: 'shortage', label: 'Shortage (0 or 1)' },
  { value: 'total_population', label: 'Total Population' },
  { value: 'relationship_score', label: 'Relationship Score (-100..100)' },
];

const OPS: Array<{ value: ConditionOp; label: string }> = [
  { value: 'gt', label: '>' },
  { value: 'gte', label: '>=' },
  { value: 'lt', label: '<' },
  { value: 'lte', label: '<=' },
  { value: 'eq', label: '==' },
  { value: 'neq', label: '!=' },
];

function LeafEditor({
  leaf,
  onChange,
  onRemove,
  factionKeys,
}: {
  leaf: Condition;
  onChange: (next: Condition) => void;
  onRemove?: () => void;
  factionKeys: string[];
}) {
  const field = leaf.field || 'population';
  const needsRelTarget = field === 'relationship_score';
  const factionScoped = ['population', 'food', 'energy', 'materials', 'technology', 'stability', 'shortage'].includes(
    field
  );

  return (
    <div className="flex flex-wrap items-center gap-2 p-2.5 rounded-lg border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950/60">
      <select
        aria-label="Condition field"
        value={field}
        onChange={(e) => {
          const nextField = e.target.value as ConditionField;
          onChange({
            field: nextField,
            op: leaf.op || 'gte',
            value: leaf.value ?? 0,
            faction_key: nextField === 'relationship_score' ? factionKeys[0] || '' : leaf.faction_key,
            target_faction_key: nextField === 'relationship_score' ? factionKeys[1] || factionKeys[0] || '' : undefined,
          });
        }}
        className="rounded-md border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 px-2.5 py-1.5 text-xs"
      >
        {FIELDS.map((f) => (
          <option key={f.value} value={f.value}>
            {f.label}
          </option>
        ))}
      </select>

      {(factionScoped || needsRelTarget) && (
        <select
          aria-label="Target faction"
          value={leaf.faction_key || ''}
          onChange={(e) => onChange({ ...leaf, faction_key: e.target.value || undefined })}
          className="rounded-md border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 px-2.5 py-1.5 text-xs"
        >
          {!needsRelTarget && <option value="">Current / Any Faction</option>}
          {!needsRelTarget && <option value="all">All Factions</option>}
          {factionKeys.map((k) => (
            <option key={k} value={k}>
              {k}
            </option>
          ))}
        </select>
      )}

      {needsRelTarget && (
        <select
          aria-label="Relationship target faction"
          value={leaf.target_faction_key || ''}
          onChange={(e) => onChange({ ...leaf, target_faction_key: e.target.value })}
          className="rounded-md border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 px-2.5 py-1.5 text-xs"
        >
          {factionKeys.map((k) => (
            <option key={k} value={k}>
              to: {k}
            </option>
          ))}
        </select>
      )}

      <select
        aria-label="Operator"
        value={leaf.op || 'gte'}
        onChange={(e) => onChange({ ...leaf, op: e.target.value as ConditionOp })}
        className="rounded-md border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 px-2.5 py-1.5 text-xs font-mono"
      >
        {OPS.map((o) => (
          <option key={o.value} value={o.value}>
            {o.label}
          </option>
        ))}
      </select>

      <input
        type="number"
        aria-label="Threshold value"
        value={leaf.value ?? 0}
        onChange={(e) => {
          const parsed = parseInt(e.target.value, 10);
          onChange({ ...leaf, value: Number.isNaN(parsed) ? 0 : parsed });
        }}
        className="w-28 rounded-md border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 px-2.5 py-1.5 text-xs font-mono"
      />

      {onRemove && (
        <button
          type="button"
          onClick={onRemove}
          aria-label="Remove clause"
          className="ml-auto p-1 text-slate-400 hover:text-rose-500"
        >
          <Trash2 className="w-4 h-4" />
        </button>
      )}
    </div>
  );
}

export function ConditionBuilder({ value, onChange, factionKeys }: ConditionBuilderProps) {
  const isGroup = Boolean(value.logic);
  const children: Condition[] = isGroup ? value.children || [] : [value];
  const logic = value.logic || 'and';

  const updateChild = (idx: number, next: Condition) => {
    if (!isGroup && children.length === 1) {
      onChange(next);
      return;
    }
    const updated = children.map((c, i) => (i === idx ? next : c));
    onChange({ logic, children: updated });
  };

  const addClause = () => {
    const newClause: Condition = { field: 'stability', op: 'lt', value: 400 };
    const nextChildren = [...children, newClause];
    onChange({ logic, children: nextChildren });
  };

  const removeClause = (idx: number) => {
    const remaining = children.filter((_, i) => i !== idx);
    if (remaining.length === 1 && remaining[0]) {
      onChange(remaining[0]);
    } else if (remaining.length > 1) {
      onChange({ logic, children: remaining });
    }
  };

  return (
    <div className="space-y-2">
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-2 text-xs">
          <span className="font-medium text-slate-600 dark:text-slate-300">Match:</span>
          <select
            aria-label="Logical combinator"
            value={logic}
            onChange={(e) => {
              const nextLogic = e.target.value as 'and' | 'or';
              if (children.length > 1) {
                onChange({ logic: nextLogic, children });
              } else {
                onChange({ logic: nextLogic, children });
              }
            }}
            className="rounded-md border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 px-2 py-1 text-xs font-semibold uppercase"
          >
            <option value="and">ALL (AND)</option>
            <option value="or">ANY (OR)</option>
          </select>
        </div>

        <button
          type="button"
          onClick={addClause}
          className="inline-flex items-center gap-1 px-2.5 py-1 rounded-md text-xs font-medium bg-cosmos-500/15 text-cosmos-600 dark:text-cosmos-300 hover:bg-cosmos-500/25"
        >
          <Plus className="w-3.5 h-3.5" />
          Add Clause
        </button>
      </div>

      <div className="space-y-2">
        {children.map((child, idx) => (
          <LeafEditor
            key={idx}
            leaf={child}
            factionKeys={factionKeys}
            onChange={(next) => updateChild(idx, next)}
            onRemove={children.length > 1 ? () => removeClause(idx) : undefined}
          />
        ))}
      </div>
    </div>
  );
}

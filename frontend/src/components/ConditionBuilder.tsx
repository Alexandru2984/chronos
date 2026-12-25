import { Plus, Trash2 } from 'lucide-react';
import {
  COMPARE_OPERATORS,
  CONDITION_FIELDS,
  type CompareOperator,
  type ConditionNode,
  type FactionState,
} from '../types/models';

interface ConditionBuilderProps {
  value: ConditionNode;
  onChange: (next: ConditionNode) => void;
  factions?: FactionState[];
  allowTargetFaction?: boolean;
}

export function ConditionBuilder({
  value,
  onChange,
  factions = [],
  allowTargetFaction = false,
}: ConditionBuilderProps) {
  const isGroup = Boolean(value.logical_op);

  const switchMode = (groupMode: boolean) => {
    if (groupMode) {
      onChange({
        logical_op: 'AND',
        conditions: [
          {
            field: value.field ?? 'stability',
            operator: value.operator ?? 'lt',
            value: value.value ?? 400,
            faction_id: value.faction_id ?? '',
          },
        ],
      });
    } else {
      const first = value.conditions?.[0];
      onChange({
        field: first?.field ?? 'stability',
        operator: first?.operator ?? 'lt',
        value: first?.value ?? 400,
        faction_id: first?.faction_id ?? '',
      });
    }
  };

  if (!isGroup) {
    return (
      <div className="space-y-2 rounded-lg border border-slate-200 dark:border-slate-700 p-3 bg-slate-50/70 dark:bg-slate-900/50">
        <div className="flex items-center justify-between">
          <span className="text-xs font-semibold uppercase tracking-wider text-slate-500 dark:text-slate-400">
            Single Condition
          </span>
          <button
            type="button"
            onClick={() => switchMode(true)}
            className="text-xs text-sky-600 dark:text-sky-400 hover:underline font-medium"
          >
            Convert to AND/OR Group
          </button>
        </div>
        <LeafConditionRow
          leaf={value}
          onChange={onChange}
          factions={factions}
          allowTargetFaction={allowTargetFaction}
        />
      </div>
    );
  }

  const children = value.conditions ?? [];

  const updateChild = (idx: number, nextLeaf: ConditionNode) => {
    const next = [...children];
    next[idx] = nextLeaf;
    onChange({ ...value, conditions: next });
  };

  const addChild = () => {
    onChange({
      ...value,
      conditions: [
        ...children,
        { field: 'population', operator: 'gte', value: 100, faction_id: '' },
      ],
    });
  };

  const removeChild = (idx: number) => {
    if (children.length <= 1) return;
    onChange({
      ...value,
      conditions: children.filter((_, i) => i !== idx),
    });
  };

  return (
    <div className="space-y-3 rounded-lg border border-slate-200 dark:border-slate-700 p-3 bg-slate-50/70 dark:bg-slate-900/50">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <label className="text-xs font-semibold uppercase tracking-wider text-slate-500 dark:text-slate-400">
            Logical Group
          </label>
          <select
            aria-label="Logical operator"
            value={value.logical_op}
            onChange={(e) => onChange({ ...value, logical_op: e.target.value as 'AND' | 'OR' })}
            className="px-2.5 py-1 rounded-md text-xs font-semibold border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800"
          >
            <option value="AND">ALL match (AND)</option>
            <option value="OR">ANY matches (OR)</option>
          </select>
        </div>

        <div className="flex items-center gap-3">
          <button
            type="button"
            onClick={addChild}
            className="inline-flex items-center gap-1 text-xs font-medium text-sky-600 dark:text-sky-400 hover:underline"
          >
            <Plus className="w-3.5 h-3.5" />
            Add Clause
          </button>
          <button
            type="button"
            onClick={() => switchMode(false)}
            className="text-xs text-slate-500 hover:text-slate-700 dark:hover:text-slate-300"
          >
            Single Predicate
          </button>
        </div>
      </div>

      <div className="space-y-2">
        {children.map((child, idx) => (
          <div key={idx} className="flex items-center gap-2">
            <div className="flex-1">
              <LeafConditionRow
                leaf={child}
                onChange={(next) => updateChild(idx, next)}
                factions={factions}
                allowTargetFaction={allowTargetFaction}
              />
            </div>
            {children.length > 1 && (
              <button
                type="button"
                aria-label="Remove clause"
                onClick={() => removeChild(idx)}
                className="p-1.5 rounded-md text-rose-500 hover:bg-rose-50 dark:hover:bg-rose-950/40"
              >
                <Trash2 className="w-4 h-4" />
              </button>
            )}
          </div>
        ))}
      </div>
    </div>
  );
}

function LeafConditionRow({
  leaf,
  onChange,
  factions,
  allowTargetFaction,
}: {
  leaf: ConditionNode;
  onChange: (next: ConditionNode) => void;
  factions: FactionState[];
  allowTargetFaction: boolean;
}) {
  return (
    <div className="grid grid-cols-1 sm:grid-cols-12 gap-2">
      {allowTargetFaction && (
        <select
          aria-label="Condition faction scope"
          value={leaf.faction_id ?? ''}
          onChange={(e) => onChange({ ...leaf, faction_id: e.target.value || undefined })}
          className="sm:col-span-3 px-2.5 py-1.5 rounded-md text-sm border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800"
        >
          <option value="">Default / Global</option>
          {factions.map((f) => (
            <option key={f.id} value={f.id}>
              {f.name} ({f.id})
            </option>
          ))}
        </select>
      )}
      <select
        aria-label="Condition field"
        value={leaf.field ?? 'stability'}
        onChange={(e) => onChange({ ...leaf, field: e.target.value })}
        className={`${
          allowTargetFaction ? 'sm:col-span-4' : 'sm:col-span-5'
        } px-2.5 py-1.5 rounded-md text-sm border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800`}
      >
        {CONDITION_FIELDS.map((f) => (
          <option key={f.value} value={f.value}>
            {f.label}
          </option>
        ))}
      </select>
      <select
        aria-label="Condition operator"
        value={leaf.operator ?? 'lt'}
        onChange={(e) => onChange({ ...leaf, operator: e.target.value as CompareOperator })}
        className="sm:col-span-4 px-2.5 py-1.5 rounded-md text-sm border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800"
      >
        {COMPARE_OPERATORS.map((op) => (
          <option key={op.value} value={op.value}>
            {op.label}
          </option>
        ))}
      </select>
      <input
        type="number"
        aria-label="Condition threshold value"
        value={leaf.value ?? 0}
        onChange={(e) => onChange({ ...leaf, value: Number(e.target.value) || 0 })}
        className="sm:col-span-3 px-2.5 py-1.5 rounded-md text-sm border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800"
      />
    </div>
  );
}

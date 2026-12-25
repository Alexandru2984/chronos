import type { Condition, Faction } from '../types/chronos';
import { Button } from './ui';
import { Plus, Trash2 } from 'lucide-react';

const FACTION_FIELDS = ['population', 'food', 'energy', 'materials', 'technology', 'stability'] as const;
const GLOBAL_FIELDS = [
  'tick',
  'total_population',
  'total_food',
  'total_energy',
  'total_materials',
  'avg_technology',
  'avg_stability',
] as const;
const OPERATORS = [
  { value: 'gt', label: '>' },
  { value: 'gte', label: '>=' },
  { value: 'lt', label: '<' },
  { value: 'lte', label: '<=' },
  { value: 'eq', label: '==' },
  { value: 'neq', label: '!=' },
] as const;

export function defaultLeafCondition(factions: Faction[], allowSelf = false): Condition {
  return {
    scope: 'faction',
    target_key: allowSelf ? 'self' : factions[0]?.stable_key || 'self',
    field: 'food',
    operator: 'lt',
    value: 100,
  };
}

export function ConditionBuilder({
  value,
  onChange,
  factions,
  allowSelf = false,
}: {
  value: Condition;
  onChange: (next: Condition) => void;
  factions: Faction[];
  allowSelf?: boolean;
}) {
  const isGroup = value.combinator === 'AND' || value.combinator === 'OR';

  const switchMode = (mode: 'leaf' | 'AND' | 'OR') => {
    if (mode === 'leaf') {
      onChange(defaultLeafCondition(factions, allowSelf));
    } else {
      const existing = value.children && value.children.length > 0 ? value.children : [defaultLeafCondition(factions, allowSelf)];
      onChange({ combinator: mode, children: existing, value: 0 });
    }
  };

  if (isGroup) {
    const children = value.children || [];
    return (
      <div className="space-y-2 rounded-lg border border-slate-300 bg-slate-50/70 p-3 dark:border-slate-700 dark:bg-slate-900/50">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            <span className="text-xs font-semibold uppercase text-slate-500">Group</span>
            <select
              aria-label="Condition combinator"
              value={value.combinator}
              onChange={(e) => onChange({ ...value, combinator: e.target.value as 'AND' | 'OR' })}
              className="rounded border border-slate-300 bg-white px-2 py-1 text-xs dark:border-slate-700 dark:bg-slate-950"
            >
              <option value="AND">ALL (AND)</option>
              <option value="OR">ANY (OR)</option>
            </select>
          </div>
          <div className="flex items-center gap-1.5">
            <Button
              type="button"
              size="sm"
              variant="secondary"
              onClick={() =>
                onChange({ ...value, children: [...children, defaultLeafCondition(factions, allowSelf)] })
              }
            >
              <Plus className="h-3.5 w-3.5" /> Add Clause
            </Button>
            <Button type="button" size="sm" variant="ghost" onClick={() => switchMode('leaf')}>
              Single Rule
            </Button>
          </div>
        </div>
        <div className="space-y-2 pl-2 border-l-2 border-cyan-500/40">
          {children.map((child, idx) => (
            <div key={idx} className="flex items-start gap-2">
              <div className="flex-1">
                <ConditionBuilder
                  value={child}
                  factions={factions}
                  allowSelf={allowSelf}
                  onChange={(updated) => {
                    const next = [...children];
                    next[idx] = updated;
                    onChange({ ...value, children: next });
                  }}
                />
              </div>
              {children.length > 1 && (
                <button
                  type="button"
                  aria-label="Remove clause"
                  onClick={() => onChange({ ...value, children: children.filter((_, i) => i !== idx) })}
                  className="p-1.5 text-rose-500 hover:bg-rose-500/10 rounded"
                >
                  <Trash2 className="h-3.5 w-3.5" />
                </button>
              )}
            </div>
          ))}
        </div>
      </div>
    );
  }

  const scope = value.scope || 'faction';
  const fields = scope === 'global' ? GLOBAL_FIELDS : FACTION_FIELDS;

  return (
    <div className="flex flex-wrap items-center gap-2 rounded-lg border border-slate-200 bg-white p-2.5 dark:border-slate-800 dark:bg-slate-950">
      <select
        aria-label="Condition scope"
        value={scope}
        onChange={(e) => {
          const nextScope = e.target.value as 'faction' | 'global';
          onChange({
            ...value,
            scope: nextScope,
            field: nextScope === 'global' ? 'tick' : 'food',
            target_key: nextScope === 'global' ? '' : allowSelf ? 'self' : factions[0]?.stable_key || 'self',
          });
        }}
        className="rounded border border-slate-300 bg-white px-2 py-1 text-xs dark:border-slate-700 dark:bg-slate-900"
      >
        <option value="faction">Faction</option>
        <option value="global">Global</option>
      </select>

      {scope === 'faction' && (
        <select
          aria-label="Target faction"
          value={value.target_key || (allowSelf ? 'self' : factions[0]?.stable_key || '')}
          onChange={(e) => onChange({ ...value, target_key: e.target.value })}
          className="rounded border border-slate-300 bg-white px-2 py-1 text-xs dark:border-slate-700 dark:bg-slate-900"
        >
          {allowSelf && <option value="self">Evaluated Faction (self)</option>}
          {factions.map((f) => (
            <option key={f.stable_key} value={f.stable_key}>
              {f.name} ({f.stable_key})
            </option>
          ))}
        </select>
      )}

      <select
        aria-label="Condition field"
        value={value.field || fields[0]}
        onChange={(e) => onChange({ ...value, field: e.target.value })}
        className="rounded border border-slate-300 bg-white px-2 py-1 text-xs dark:border-slate-700 dark:bg-slate-900"
      >
        {fields.map((f) => (
          <option key={f} value={f}>
            {f}
          </option>
        ))}
      </select>

      <select
        aria-label="Condition operator"
        value={value.operator || 'lt'}
        onChange={(e) => onChange({ ...value, operator: e.target.value as Condition['operator'] })}
        className="rounded border border-slate-300 bg-white px-2 py-1 text-xs dark:border-slate-700 dark:bg-slate-900"
      >
        {OPERATORS.map((op) => (
          <option key={op.value} value={op.value}>
            {op.label}
          </option>
        ))}
      </select>

      <input
        type="number"
        aria-label="Condition value"
        value={value.value}
        onChange={(e) => onChange({ ...value, value: Number(e.target.value) || 0 })}
        className="w-24 rounded border border-slate-300 bg-white px-2 py-1 text-xs dark:border-slate-700 dark:bg-slate-900"
      />

      <Button type="button" size="sm" variant="ghost" onClick={() => switchMode('AND')}>
        + Group (AND/OR)
      </Button>
    </div>
  );
}

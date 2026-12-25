import { useState, type FormEvent } from 'react';
import type { Action, Params, Rule } from '../api/types';
import { DEFAULT_PARAMS, PARAM_INFO, PARAM_NAMES } from '../lib/definition';
import { uniqueKey } from '../lib/format';
import { ConditionBuilder, newComparison, type FactionOption } from './ConditionBuilder';
import { Button, EmptyState, IntField, SelectField, TextField } from './ui';

export function ParamsEditor({ value, onChange, baseline = DEFAULT_PARAMS }: { value: Params; onChange: (value: Params) => void; baseline?: Params }) {
  return (
    <div className="space-y-3">
      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
        {PARAM_NAMES.map((name) => (
          <IntField
            key={name}
            label={PARAM_INFO[name].label + (value[name] !== baseline[name] ? ' •' : '')}
            hint={PARAM_INFO[name].help}
            max={PARAM_INFO[name].max}
            value={value[name]}
            onChange={(v) => onChange({ ...value, [name]: v })}
          />
        ))}
      </div>
      <Button small onClick={() => onChange({ ...baseline })}>
        Reset these values
      </Button>
    </div>
  );
}

interface Props {
  rules: Rule[];
  factions: FactionOption[];
  onChange: (rules: Rule[]) => void;
}

export function RulesEditor({ rules, factions, onChange }: Props) {
  const [name, setName] = useState('');
  const update = (index: number, next: Rule) => onChange(rules.map((r, i) => (i === index ? next : r)));

  const add = (event: FormEvent) => {
    event.preventDefault();
    if (!name.trim()) return;
    onChange([
      ...rules,
      {
        id: uniqueKey(name, rules.map((r) => r.id)),
        name: name.trim(),
        priority: 0,
        condition: newComparison(),
        actions: [{ parameter: 'foodProductionRate', operation: 'multiply', value: 10_000 }],
      },
    ]);
    setName('');
  };

  return (
    <div className="space-y-3">
      <p className="text-sm text-muted">
        Conditional rules adjust the parameters above for a faction while their condition holds. They apply from the lowest to
        the highest priority, so the highest wins.
      </p>
      <form onSubmit={add} className="flex flex-wrap items-end gap-2">
        <TextField label="New rule name" value={name} maxLength={100} onChange={(e) => setName(e.target.value)} wrapperClassName="flex-1 min-w-48" />
        <Button type="submit">Add rule</Button>
      </form>
      {rules.length === 0 && <EmptyState title="No conditional rules">The base parameters apply to every faction.</EmptyState>}
      {rules.map((rule, index) => {
        const setActions = (actions: Action[]) => update(index, { ...rule, actions });
        return (
          <fieldset key={rule.id} className="card space-y-3">
            <legend className="px-1 font-medium">
              {rule.name || 'Unnamed rule'} <code className="text-xs text-muted">{rule.id}</code>
            </legend>
            <div className="grid gap-3 sm:grid-cols-3">
              <TextField label="Rule name" value={rule.name} maxLength={100} onChange={(e) => update(index, { ...rule, name: e.target.value })} />
              <IntField label="Priority" min={-1000} max={1000} value={rule.priority} onChange={(priority) => update(index, { ...rule, priority })} />
              <SelectField
                label="Applies to"
                value={rule.appliesTo ?? ''}
                onChange={(e) => {
                  const { appliesTo: _previous, ...rest } = rule;
                  update(index, e.target.value ? { ...rest, appliesTo: e.target.value } : rest);
                }}
              >
                <option value="">Every faction</option>
                {factions.map((f) => (
                  <option key={f.key} value={f.key}>
                    {f.name}
                  </option>
                ))}
              </SelectField>
            </div>
            <label className="flex items-center gap-2 text-sm">
              <input
                type="checkbox"
                checked={Boolean(rule.condition)}
                onChange={(e) => {
                  const { condition: _previous, ...rest } = rule;
                  update(index, e.target.checked ? { ...rest, condition: newComparison() } : rest);
                }}
              />
              Only when a condition holds
            </label>
            {rule.condition && (
              <ConditionBuilder value={rule.condition} factions={factions} requireFaction={false} onChange={(condition) => update(index, { ...rule, condition })} />
            )}
            <div className="space-y-2">
              <p className="text-sm font-medium">Changes</p>
              {rule.actions.map((action, i) => {
                const patch = (changes: Partial<Action>) => setActions(rule.actions.map((a, j) => (j === i ? { ...a, ...changes } : a)));
                return (
                  <div key={i} className="grid items-end gap-2 sm:grid-cols-[1fr_10rem_8rem_auto]">
                    <SelectField label="Parameter" value={action.parameter} onChange={(e) => patch({ parameter: e.target.value as keyof Params })}>
                      {PARAM_NAMES.map((p) => (
                        <option key={p} value={p}>
                          {PARAM_INFO[p].label}
                        </option>
                      ))}
                    </SelectField>
                    <SelectField label="Operation" value={action.operation} onChange={(e) => patch({ operation: e.target.value as Action['operation'] })}>
                      <option value="set">Set to</option>
                      <option value="add">Add</option>
                      <option value="multiply">Multiply (bp)</option>
                    </SelectField>
                    <IntField label="Amount" min={-1_000_000} max={1_000_000} value={action.value} onChange={(value) => patch({ value })} />
                    <Button small variant="ghost" disabled={rule.actions.length === 1} onClick={() => setActions(rule.actions.filter((_, j) => j !== i))} aria-label="Remove change">
                      ✕
                    </Button>
                  </div>
                );
              })}
              <Button small onClick={() => setActions([...rule.actions, { parameter: 'stabilityRecovery', operation: 'add', value: 1 }])}>
                Add change
              </Button>
            </div>
            <div className="flex justify-end">
              <Button small variant="danger" onClick={() => onChange(rules.filter((_, i) => i !== index))} aria-label={`Remove rule ${rule.name}`}>
                Remove rule
              </Button>
            </div>
          </fieldset>
        );
      })}
    </div>
  );
}

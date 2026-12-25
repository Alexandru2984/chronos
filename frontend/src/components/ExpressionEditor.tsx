import type { Comparator, Effect, Faction, Predicate } from '../types';
import { Field } from './ui';

export const COMPARATORS: Array<{ value: Comparator; label: string }> = [
  { value: 'gt', label: 'greater than' },
  { value: 'gte', label: 'greater or equal' },
  { value: 'lt', label: 'less than' },
  { value: 'lte', label: 'less or equal' },
  { value: 'eq', label: 'equal' },
  { value: 'ne', label: 'not equal' },
];

export const RESOURCE_FIELDS = ['population', 'food', 'energy', 'materials', 'technology', 'stability', 'tick'];

export const EFFECT_RESOURCES: Array<{ value: Effect['resource']; label: string }> = [
  { value: 'food', label: 'Food' },
  { value: 'energy', label: 'Energy' },
  { value: 'materials', label: 'Materials' },
  { value: 'population', label: 'Population' },
  { value: 'technology', label: 'Technology' },
  { value: 'stability', label: 'Stability' },
  { value: 'relationship', label: 'Relationship score' },
];

export function defaultPredicate(): Predicate {
  return { comparator: 'gte', field: 'stability', value: 500 };
}

export function PredicateEditor({
  value,
  onChange,
  factions,
  prefix,
}: {
  value: Predicate;
  onChange: (p: Predicate) => void;
  factions: Faction[];
  prefix: string;
}) {
  const isGroup = value.op === 'AND' || value.op === 'OR';
  const fieldOptions = [
    ...RESOURCE_FIELDS,
    ...factions.flatMap((f) => RESOURCE_FIELDS.filter((x) => x !== 'tick').map((x) => `${x}:${f.id}`)),
    ...factions.flatMap((a) => factions.filter((b) => b.id !== a.id).map((b) => `relationship:${a.id}:${b.id}`)),
  ];

  return (
    <div className="space-y-2 rounded-lg border p-3" style={{ borderColor: 'var(--border)' }}>
      <div className="flex flex-wrap gap-2 items-end">
        <Field label="Logic" htmlFor={`${prefix}-op`}>
          <select
            id={`${prefix}-op`}
            className="ch-select w-32"
            value={isGroup ? value.op : 'compare'}
            onChange={(e) => {
              if (e.target.value === 'AND' || e.target.value === 'OR') {
                onChange({ op: e.target.value, conditions: [defaultPredicate(), defaultPredicate()] });
              } else {
                onChange(defaultPredicate());
              }
            }}
          >
            <option value="compare">Comparison</option>
            <option value="AND">AND group</option>
            <option value="OR">OR group</option>
          </select>
        </Field>
        {!isGroup && (
          <>
            <Field label="Field" htmlFor={`${prefix}-field`}>
              <select
                id={`${prefix}-field`}
                className="ch-select w-48"
                value={value.field ?? 'stability'}
                onChange={(e) => onChange({ ...value, field: e.target.value })}
              >
                {fieldOptions.map((f) => <option key={f} value={f}>{f}</option>)}
              </select>
            </Field>
            <Field label="Operator" htmlFor={`${prefix}-cmp`}>
              <select
                id={`${prefix}-cmp`}
                className="ch-select w-40"
                value={value.comparator ?? 'gte'}
                onChange={(e) => onChange({ ...value, comparator: e.target.value as Comparator })}
              >
                {COMPARATORS.map((c) => <option key={c.value} value={c.value}>{c.label}</option>)}
              </select>
            </Field>
            <Field label="Value" htmlFor={`${prefix}-val`}>
              <input
                id={`${prefix}-val`}
                type="number"
                className="ch-input w-28"
                value={value.value ?? 0}
                onChange={(e) => onChange({ ...value, value: Math.trunc(Number(e.target.value) || 0) })}
              />
            </Field>
          </>
        )}
      </div>
      {isGroup && (
        <div className="space-y-2 pl-3 border-l-2" style={{ borderColor: 'var(--accent)' }}>
          {(value.conditions ?? []).map((cond, idx) => (
            <PredicateEditor
              key={idx}
              prefix={`${prefix}-${idx}`}
              value={cond}
              factions={factions}
              onChange={(next) => {
                const conditions = [...(value.conditions ?? [])];
                conditions[idx] = next;
                onChange({ ...value, conditions });
              }}
            />
          ))}
          <div className="flex gap-2">
            <button type="button"
              className="ch-btn text-xs"
              onClick={() => onChange({ ...value, conditions: [...(value.conditions ?? []), defaultPredicate()] })}
              disabled={(value.conditions?.length ?? 0) >= 8}
            >
              + Condition
            </button>
            {(value.conditions?.length ?? 0) > 2 && (
              <button type="button"
                className="ch-btn ch-btn-danger text-xs"
                onClick={() => onChange({ ...value, conditions: (value.conditions ?? []).slice(0, -1) })}
              >
                − Last condition
              </button>
            )}
          </div>
        </div>
      )}
    </div>
  );
}

export function EffectsEditor({
  effects,
  onChange,
  factions,
}: {
  effects: Effect[];
  onChange: (effects: Effect[]) => void;
  factions: Faction[];
}) {
  const update = (idx: number, patch: Partial<Effect>) => {
    onChange(effects.map((e, i) => (i === idx ? { ...e, ...patch } : e)));
  };
  const firstId = factions[0]?.id ?? '';

  return (
    <div className="space-y-2">
      <div className="flex items-center justify-between">
        <span className="text-xs font-semibold uppercase" style={{ color: 'var(--muted)' }}>Effects</span>
        <button type="button"
          className="ch-btn text-xs"
          onClick={() => onChange([...effects, { target_faction_id: firstId, resource: 'food', delta: 50 }])}
          disabled={factions.length === 0 || effects.length >= 32}
        >
          + Add effect
        </button>
      </div>
      {effects.map((e, idx) => (
        <div key={idx} className="grid gap-2 sm:grid-cols-12 items-end rounded-lg border p-2" style={{ borderColor: 'var(--border)' }}>
          <div className="sm:col-span-4">
            <Field label="Resource" htmlFor={`eff-res-${idx}`}>
              <select
                id={`eff-res-${idx}`}
                className="ch-select"
                value={e.resource}
                onChange={(ev) => {
                  const resource = ev.target.value as Effect['resource'];
                  if (resource === 'relationship' && factions.length >= 2) {
                    update(idx, {
                      resource,
                      target_faction_id: '',
                      source_faction_id: factions[0]!.id,
                      destination_faction_id: factions[1]!.id,
                    });
                  } else {
                    update(idx, {
                      resource,
                      target_faction_id: e.target_faction_id || firstId,
                      source_faction_id: '',
                      destination_faction_id: '',
                    });
                  }
                }}
              >
                {EFFECT_RESOURCES.map((r) => <option key={r.value} value={r.value}>{r.label}</option>)}
              </select>
            </Field>
          </div>
          {e.resource === 'relationship' ? (
            <>
              <div className="sm:col-span-3">
                <Field label="From" htmlFor={`eff-src-${idx}`}>
                  <select id={`eff-src-${idx}`} className="ch-select" value={e.source_faction_id ?? ''} onChange={(ev) => update(idx, { source_faction_id: ev.target.value })}>
                    {factions.map((f) => <option key={f.id} value={f.id}>{f.name}</option>)}
                  </select>
                </Field>
              </div>
              <div className="sm:col-span-3">
                <Field label="To" htmlFor={`eff-dst-${idx}`}>
                  <select id={`eff-dst-${idx}`} className="ch-select" value={e.destination_faction_id ?? ''} onChange={(ev) => update(idx, { destination_faction_id: ev.target.value })}>
                    {factions.map((f) => <option key={f.id} value={f.id}>{f.name}</option>)}
                  </select>
                </Field>
              </div>
            </>
          ) : (
            <div className="sm:col-span-6">
              <Field label="Faction" htmlFor={`eff-fac-${idx}`}>
                <select id={`eff-fac-${idx}`} className="ch-select" value={e.target_faction_id ?? ''} onChange={(ev) => update(idx, { target_faction_id: ev.target.value })}>
                  {factions.map((f) => <option key={f.id} value={f.id}>{f.name} ({f.id})</option>)}
                </select>
              </Field>
            </div>
          )}
          <div className="sm:col-span-2">
            <Field label="Delta" htmlFor={`eff-delta-${idx}`}>
              <input
                id={`eff-delta-${idx}`}
                type="number"
                className="ch-input"
                value={e.delta}
                onChange={(ev) => update(idx, { delta: Math.trunc(Number(ev.target.value) || 0) })}
              />
            </Field>
          </div>
          <div className="sm:col-span-1 flex justify-end">
            <button type="button" className="ch-btn ch-btn-danger text-xs px-2" aria-label={`Remove effect ${idx + 1}`} onClick={() => onChange(effects.filter((_, i) => i !== idx))}>×</button>
          </div>
        </div>
      ))}
    </div>
  );
}

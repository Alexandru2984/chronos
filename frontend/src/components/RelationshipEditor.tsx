import type { Faction, Relationship } from '../types';
import { Field, Panel } from './ui';

interface Props {
  factions: Faction[];
  relationships: Relationship[];
  onChange: (relationships: Relationship[]) => void;
  disabled?: boolean;
}

export function statusForScore(score: number): Relationship['status'] {
  return score > 0 ? 'cooperation' : score < 0 ? 'hostility' : 'neutral';
}

export function RelationshipEditor({ factions, relationships, onChange, disabled }: Props) {
  const add = () => {
    if (factions.length < 2) return;
    const a = factions[0]!;
    const b = factions[1]!;
    if (!a || !b) return;
    onChange([...relationships, { source_faction_id: a.id, target_faction_id: b.id, score: 25, status: 'cooperation' }]);
  };
  const update = (idx: number, patch: Partial<Relationship>) => {
    onChange(relationships.map((r, i) => (i === idx ? { ...r, ...patch } : r)));
  };

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between gap-2">
        <h2 className="text-lg font-bold">Diplomatic relationships</h2>
        {!disabled && (
          <button type="button" className="ch-btn ch-btn-primary text-xs" onClick={add} disabled={factions.length < 2}>
            + Add relationship
          </button>
        )}
      </div>
      {factions.length < 2 && <p className="text-sm" style={{ color: 'var(--muted)' }}>Add at least two factions to define relationships.</p>}
      {relationships.map((r, idx) => (
        <Panel key={idx}>
          <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4 items-end">
            <Field label="Source faction" htmlFor={`rel-src-${idx}`}>
              <select
                id={`rel-src-${idx}`}
                className="ch-select"
                value={r.source_faction_id}
                disabled={disabled}
                onChange={(e) => update(idx, { source_faction_id: e.target.value })}
              >
                {factions.map((f) => <option key={f.id} value={f.id}>{f.name} ({f.id})</option>)}
              </select>
            </Field>
            <Field label="Target faction" htmlFor={`rel-dst-${idx}`}>
              <select
                id={`rel-dst-${idx}`}
                className="ch-select"
                value={r.target_faction_id}
                disabled={disabled}
                onChange={(e) => update(idx, { target_faction_id: e.target.value })}
              >
                {factions.map((f) => <option key={f.id} value={f.id}>{f.name} ({f.id})</option>)}
              </select>
            </Field>
            <Field label="Score (-100..100)" htmlFor={`rel-score-${idx}`}>
              <input
                id={`rel-score-${idx}`}
                type="number"
                min={-100}
                max={100}
                className="ch-input"
                value={r.score}
                disabled={disabled}
                onChange={(e) => {
                  const score = Math.max(-100, Math.min(100, Math.trunc(Number(e.target.value) || 0)));
                  update(idx, { score, status: statusForScore(score) });
                }}
              />
            </Field>
            <div className="flex items-center gap-2">
              <span className="ch-tag">{r.status}</span>
              {!disabled && (
                <button type="button" className="ch-btn ch-btn-danger text-xs" onClick={() => onChange(relationships.filter((_, i) => i !== idx))}>
                  Remove
                </button>
              )}
            </div>
          </div>
        </Panel>
      ))}
    </div>
  );
}

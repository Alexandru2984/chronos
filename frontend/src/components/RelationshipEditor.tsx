import type { Faction, Relationship, RelationshipStatus } from '../api/types';
import { Button, EmptyState, IntField, SelectField } from './ui';

export const statusForScore = (score: number): RelationshipStatus =>
  score >= 25 ? 'cooperative' : score <= -25 ? 'hostile' : 'neutral';

interface Props {
  factions: Faction[];
  relationships: Relationship[];
  onChange: (relationships: Relationship[]) => void;
}

export function RelationshipEditor({ factions, relationships, onChange }: Props) {
  const taken = new Set(relationships.map((r) => `${r.source}>${r.target}`));
  const free = factions
    .flatMap((a) => factions.filter((b) => b.key !== a.key).map((b) => [a.key, b.key] as const))
    .find(([a, b]) => !taken.has(`${a}>${b}`));
  const update = (index: number, changes: Partial<Relationship>) =>
    onChange(relationships.map((r, i) => (i === index ? { ...r, ...changes } : r)));
  const options = factions.map((f) => (
    <option key={f.key} value={f.key}>
      {f.name}
    </option>
  ));

  return (
    <div className="space-y-3">
      {factions.length < 2 && <EmptyState title="Add at least two factions">Diplomacy needs someone to talk to.</EmptyState>}
      {relationships.map((r, index) => (
        <fieldset key={index} className="card grid items-end gap-3 sm:grid-cols-[1fr_1fr_7rem_9rem_auto]">
          <legend className="sr-only">Relationship {index + 1}</legend>
          <SelectField label="From" value={r.source} onChange={(e) => update(index, { source: e.target.value })}>
            {options}
          </SelectField>
          <SelectField label="Toward" value={r.target} onChange={(e) => update(index, { target: e.target.value })}>
            {options}
          </SelectField>
          <IntField label="Score" min={-100} max={100} value={r.score} onChange={(score) => update(index, { score, status: statusForScore(score) })} />
          <SelectField label="Status" value={r.status} onChange={(e) => update(index, { status: e.target.value as RelationshipStatus })}>
            <option value="cooperative">Cooperative</option>
            <option value="neutral">Neutral</option>
            <option value="hostile">Hostile</option>
          </SelectField>
          <Button small variant="danger" onClick={() => onChange(relationships.filter((_, i) => i !== index))} aria-label={`Remove relationship ${index + 1}`}>
            Remove
          </Button>
        </fieldset>
      ))}
      <Button disabled={!free} onClick={() => free && onChange([...relationships, { source: free[0], target: free[1], score: 0, status: 'neutral' }])}>
        Add relationship
      </Button>
      <p className="text-xs text-muted">Relationships are directed. Scores run from −100 (hostile) to 100 (cooperative).</p>
    </div>
  );
}

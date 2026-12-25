import { useState, type FormEvent } from 'react';
import { errorMessage } from '../api/client';
import type { EventEffect, EventInput, RelationshipDelta } from '../api/types';
import { ConditionEditor, defaultCondition } from './ConditionEditor';
import { Button, Checkbox, InlineError, Input, Select, Textarea } from './ui';
import type { Condition } from '../api/types';

const stableIdPattern = /^[a-z0-9][a-z0-9_-]{0,63}$/;

const effectFields: Array<{ key: keyof Omit<EventEffect, 'relationship_deltas'>; label: string; hint: string }> = [
  { key: 'food_delta', label: 'Food delta', hint: 'Positive adds, negative removes' },
  { key: 'energy_delta', label: 'Energy delta', hint: 'Positive adds, negative removes' },
  { key: 'materials_delta', label: 'Materials delta', hint: 'Positive adds, negative removes' },
  { key: 'population_delta', label: 'Population delta', hint: 'People added or removed' },
  { key: 'technology_delta', label: 'Technology delta', hint: '-1000 to 1000' },
  { key: 'stability_delta', label: 'Stability delta', hint: '-1000 to 1000' },
];

export function EventForm({
  factionIds,
  currentTick = 0,
  submitLabel = 'Create event',
  onSubmit,
  onCancel,
}: {
  factionIds: string[];
  currentTick?: number;
  submitLabel?: string;
  onSubmit: (payload: EventInput) => Promise<void>;
  onCancel?: () => void;
}) {
  const [id, setId] = useState('');
  const [name, setName] = useState('');
  const [description, setDescription] = useState('');
  const [triggerType, setTriggerType] = useState<'scheduled' | 'conditional'>('scheduled');
  const [scheduledTick, setScheduledTick] = useState(currentTick + 1);
  const [repeatEvery, setRepeatEvery] = useState(0);
  const [oneTime, setOneTime] = useState(true);
  const [condition, setCondition] = useState<Condition>(() => defaultCondition(factionIds[0] ?? '*'));
  const [targetFactionId, setTargetFactionId] = useState('*');
  const [chance, setChance] = useState(10000);
  const [enabled, setEnabled] = useState(true);
  const [effects, setEffects] = useState<Record<string, number>>({
    food_delta: 0,
    energy_delta: 0,
    materials_delta: 0,
    population_delta: 0,
    technology_delta: 0,
    stability_delta: 0,
  });
  const [relationshipDeltas, setRelationshipDeltas] = useState<RelationshipDelta[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  const num = (raw: string) => (raw === '' ? 0 : Number(raw));

  const validate = (): string | null => {
    if (!stableIdPattern.test(id)) {
      return 'Event ID must start with a lowercase letter or digit and contain only lowercase letters, digits, "_" or "-".';
    }
    if (!name.trim()) return 'Name is required.';
    if (triggerType === 'scheduled') {
      if (!Number.isInteger(scheduledTick) || scheduledTick < 1) return 'Scheduled tick must be a positive integer.';
      if (scheduledTick <= currentTick) return `Scheduled tick must be greater than the current tick (${currentTick}).`;
      if (!Number.isInteger(repeatEvery) || repeatEvery < 0) return 'Repeat interval must be a non-negative integer.';
    }
    if (!Number.isInteger(chance) || chance < 0 || chance > 10000) return 'Chance must be an integer between 0 and 10000 basis points.';
    for (const rd of relationshipDeltas) {
      if (!rd.source || !rd.target) return 'Relationship deltas need a source and target faction.';
      if (rd.source === rd.target) return 'Relationship source and target must differ.';
      if (rd.delta < -200 || rd.delta > 200) return 'Relationship delta must be between -200 and 200.';
    }
    return null;
  };

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    const v = validate();
    if (v) {
      setError(v);
      return;
    }
    setError(null);
    const effectPayload: EventEffect = {};
    for (const f of effectFields) {
      const value = effects[f.key] ?? 0;
      if (value !== 0) effectPayload[f.key] = value;
    }
    if (relationshipDeltas.length > 0) effectPayload.relationship_deltas = relationshipDeltas;
    const payload: EventInput = {
      id,
      name: name.trim(),
      description: description.trim(),
      target_faction_id: targetFactionId,
      trigger_type: triggerType,
      chance_basis_points: chance,
      effects: effectPayload,
      enabled,
    };
    if (triggerType === 'scheduled') {
      payload.scheduled_tick = scheduledTick;
      payload.repeat_every = repeatEvery;
    } else {
      payload.condition = condition;
      payload.one_time = oneTime;
    }
    setSaving(true);
    try {
      await onSubmit(payload);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setSaving(false);
    }
  };

  return (
    <form onSubmit={handleSubmit} className="space-y-5" noValidate>
      <InlineError message={error} />
      <div className="grid gap-4 sm:grid-cols-2">
        <Input
          label="Event ID"
          value={id}
          onChange={(e) => setId(e.target.value)}
          hint="Stable identifier, e.g. great-famine"
          required
        />
        <Input label="Name" value={name} onChange={(e) => setName(e.target.value)} required />
      </div>
      <Textarea
        label="Description"
        value={description}
        onChange={(e) => setDescription(e.target.value)}
        placeholder="What happens and why it matters…"
      />

      <div className="grid gap-4 sm:grid-cols-2">
        <Select
          label="Trigger type"
          value={triggerType}
          onChange={(e) => setTriggerType(e.target.value === 'conditional' ? 'conditional' : 'scheduled')}
        >
          <option value="scheduled">Scheduled — at a specific tick</option>
          <option value="conditional">Conditional — when a predicate becomes true</option>
        </Select>
        <Select
          label="Target faction"
          value={targetFactionId}
          onChange={(e) => setTargetFactionId(e.target.value)}
        >
          <option value="*">All factions</option>
          {factionIds.map((fid) => (
            <option key={fid} value={fid}>
              {fid}
            </option>
          ))}
        </Select>
      </div>

      {triggerType === 'scheduled' ? (
        <div className="grid gap-4 sm:grid-cols-2">
          <Input
            label="Scheduled tick"
            type="number"
            min={currentTick + 1}
            value={scheduledTick}
            hint={`Must be greater than current tick ${currentTick}.`}
            onChange={(e) => setScheduledTick(num(e.target.value))}
            required
          />
          <Input
            label="Repeat every N ticks (0 = one-time)"
            type="number"
            min={0}
            value={repeatEvery}
            onChange={(e) => setRepeatEvery(num(e.target.value))}
          />
        </div>
      ) : (
        <div className="space-y-3 rounded-xl border p-4">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h4 className="text-xs font-semibold uppercase tracking-wide text-slate-400">Predicate (evaluated after stability updates)</h4>
            <Checkbox label="One-time event" checked={oneTime} onChange={(e) => setOneTime(e.target.checked)} />
          </div>
          <ConditionEditor value={condition} onChange={setCondition} factionIds={factionIds} />
        </div>
      )}

      <div className="grid gap-4 sm:grid-cols-2">
        <Input
          label="Chance (basis points)"
          type="number"
          min={0}
          max={10000}
          value={chance}
          hint="10000 = always (100%). Uses deterministic seeded randomness."
          onChange={(e) => setChance(num(e.target.value))}
        />
        <div className="flex items-end pb-2">
          <Checkbox label="Enabled" checked={enabled} onChange={(e) => setEnabled(e.target.checked)} />
        </div>
      </div>

      <fieldset>
        <legend className="mb-2 text-sm font-semibold text-slate-700 dark:text-slate-300">Effects</legend>
        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
          {effectFields.map((f) => (
            <Input
              key={f.key}
              label={f.label}
              type="number"
              value={effects[f.key] ?? 0}
              hint={f.hint}
              onChange={(e) => setEffects((prev) => ({ ...prev, [f.key]: num(e.target.value) }))}
            />
          ))}
        </div>
      </fieldset>

      <fieldset>
        <div className="mb-2 flex items-center justify-between">
          <legend className="text-sm font-semibold text-slate-700 dark:text-slate-300">Diplomatic relationship effects</legend>
          <Button
            size="sm"
            variant="outline"
            onClick={() =>
              setRelationshipDeltas((prev) => [
                ...prev,
                { source: factionIds[0] ?? '', target: factionIds[1] ?? factionIds[0] ?? '', delta: 0 },
              ])
            }
          >
            + Add relationship delta
          </Button>
        </div>
        {relationshipDeltas.length === 0 && (
          <p className="text-xs text-slate-500 dark:text-slate-400">No relationship score changes.</p>
        )}
        <div className="space-y-2">
          {relationshipDeltas.map((rd, index) => (
            <div key={index} className="grid items-end gap-2 rounded-lg border p-3 sm:grid-cols-4">
              <Select
                label="Source"
                value={rd.source}
                onChange={(e) => {
                  const copy = [...relationshipDeltas];
                  copy[index] = { ...rd, source: e.target.value };
                  setRelationshipDeltas(copy);
                }}
              >
                {factionIds.map((fid) => (
                  <option key={fid} value={fid}>
                    {fid}
                  </option>
                ))}
              </Select>
              <Select
                label="Target"
                value={rd.target}
                onChange={(e) => {
                  const copy = [...relationshipDeltas];
                  copy[index] = { ...rd, target: e.target.value };
                  setRelationshipDeltas(copy);
                }}
              >
                {factionIds.map((fid) => (
                  <option key={fid} value={fid}>
                    {fid}
                  </option>
                ))}
              </Select>
              <Input
                label="Score delta (-200 to 200)"
                type="number"
                min={-200}
                max={200}
                value={rd.delta}
                onChange={(e) => {
                  const copy = [...relationshipDeltas];
                  copy[index] = { ...rd, delta: num(e.target.value) };
                  setRelationshipDeltas(copy);
                }}
              />
              <Button
                variant="ghost"
                size="sm"
                className="mb-1 text-rose-600 dark:text-rose-400"
                onClick={() => setRelationshipDeltas(relationshipDeltas.filter((_, i) => i !== index))}
              >
                Remove
              </Button>
            </div>
          ))}
        </div>
      </fieldset>

      <div className="flex justify-end gap-2 border-t pt-4">
        {onCancel && (
          <Button variant="outline" onClick={onCancel} disabled={saving}>
            Cancel
          </Button>
        )}
        <Button type="submit" loading={saving}>
          {submitLabel}
        </Button>
      </div>
    </form>
  );
}

import { useState, type FormEvent } from 'react';
import { errorMessage } from '../api/client';
import type { FactionInput } from '../api/types';
import { Button, InlineError, Input, Textarea } from './ui';

export const emptyFaction: FactionInput = {
  stable_id: '',
  name: '',
  description: '',
  population: 100,
  food: 100,
  energy: 100,
  materials: 100,
  technology: 10,
  stability: 500,
  production_modifiers: { food: 0, energy: 0, materials: 0 },
  consumption_modifiers: { food: 0, energy: 0, materials: 0 },
};

const stableIdPattern = /^[a-z0-9][a-z0-9_-]{0,63}$/;

export function FactionForm({
  initial,
  editing = false,
  submitLabel = 'Save faction',
  onSubmit,
  onCancel,
}: {
  initial?: FactionInput;
  editing?: boolean;
  submitLabel?: string;
  onSubmit: (payload: FactionInput) => Promise<void>;
  onCancel?: () => void;
}) {
  const [form, setForm] = useState<FactionInput>(() => ({
    ...(initial ?? emptyFaction),
    production_modifiers: { ...(initial?.production_modifiers ?? emptyFaction.production_modifiers) },
    consumption_modifiers: { ...(initial?.consumption_modifiers ?? emptyFaction.consumption_modifiers) },
  }));
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  const setField = <K extends keyof FactionInput>(key: K, value: FactionInput[K]) => {
    setForm((prev) => ({ ...prev, [key]: value }));
  };

  const setModifier = (kind: 'production_modifiers' | 'consumption_modifiers', key: 'food' | 'energy' | 'materials', value: number) => {
    setForm((prev) => ({ ...prev, [kind]: { ...prev[kind], [key]: value } }));
  };

  const validate = (): string | null => {
    if (!stableIdPattern.test(form.stable_id)) {
      return 'Stable ID must start with a lowercase letter or digit and contain only lowercase letters, digits, "_" or "-" (max 64 chars).';
    }
    if (!form.name.trim()) return 'Name is required.';
    for (const [label, value] of [
      ['Population', form.population],
      ['Food', form.food],
      ['Energy', form.energy],
      ['Materials', form.materials],
    ] as const) {
      if (!Number.isFinite(value) || value < 0 || !Number.isInteger(value)) return `${label} must be a non-negative integer.`;
    }
    if (!Number.isInteger(form.technology) || form.technology < 0 || form.technology > 1000) {
      return 'Technology must be an integer between 0 and 1000.';
    }
    if (!Number.isInteger(form.stability) || form.stability < 0 || form.stability > 1000) {
      return 'Stability must be an integer between 0 and 1000.';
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
    setSaving(true);
    try {
      await onSubmit({ ...form, name: form.name.trim(), description: form.description.trim() });
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setSaving(false);
    }
  };

  const intValue = (raw: string) => (raw === '' ? 0 : Number(raw));

  return (
    <form onSubmit={handleSubmit} className="space-y-5" noValidate>
      <InlineError message={error} />
      <div className="grid gap-4 sm:grid-cols-2">
        <Input
          label="Stable ID"
          value={form.stable_id}
          disabled={editing}
          hint={editing ? 'Stable IDs are immutable.' : 'e.g. alpha, solari, northern-league'}
          onChange={(e) => setField('stable_id', e.target.value)}
          required
        />
        <Input
          label="Name"
          value={form.name}
          onChange={(e) => setField('name', e.target.value)}
          required
        />
      </div>
      <Textarea
        label="Description"
        value={form.description}
        onChange={(e) => setField('description', e.target.value)}
        placeholder="Origins, culture, governing philosophy…"
      />

      <fieldset>
        <legend className="mb-2 text-sm font-semibold text-slate-700 dark:text-slate-300">Initial resources</legend>
        <div className="grid grid-cols-2 gap-3 sm:grid-cols-3">
          <Input
            label="Population"
            type="number"
            min={0}
            value={form.population}
            onChange={(e) => setField('population', intValue(e.target.value))}
          />
          <Input
            label="Food"
            type="number"
            min={0}
            value={form.food}
            onChange={(e) => setField('food', intValue(e.target.value))}
          />
          <Input
            label="Energy"
            type="number"
            min={0}
            value={form.energy}
            onChange={(e) => setField('energy', intValue(e.target.value))}
          />
          <Input
            label="Materials"
            type="number"
            min={0}
            value={form.materials}
            onChange={(e) => setField('materials', intValue(e.target.value))}
          />
          <Input
            label="Technology (0–1000)"
            type="number"
            min={0}
            max={1000}
            value={form.technology}
            onChange={(e) => setField('technology', intValue(e.target.value))}
          />
          <Input
            label="Stability (0–1000)"
            type="number"
            min={0}
            max={1000}
            value={form.stability}
            onChange={(e) => setField('stability', intValue(e.target.value))}
          />
        </div>
      </fieldset>

      <fieldset>
        <legend className="mb-1 text-sm font-semibold text-slate-700 dark:text-slate-300">Production modifiers (%)</legend>
        <p className="mb-2 text-xs text-slate-500 dark:text-slate-400">Percentage change applied to produced resources (-100 to 1000).</p>
        <div className="grid grid-cols-3 gap-3">
          {(['food', 'energy', 'materials'] as const).map((resource) => (
            <Input
              key={resource}
              label={resource[0]!.toUpperCase() + resource.slice(1)}
              type="number"
              min={-100}
              max={1000}
              value={form.production_modifiers[resource]}
              onChange={(e) => setModifier('production_modifiers', resource, intValue(e.target.value))}
            />
          ))}
        </div>
      </fieldset>

      <fieldset>
        <legend className="mb-1 text-sm font-semibold text-slate-700 dark:text-slate-300">Consumption modifiers (%)</legend>
        <p className="mb-2 text-xs text-slate-500 dark:text-slate-400">Percentage change applied to consumed resources (-100 to 1000).</p>
        <div className="grid grid-cols-3 gap-3">
          {(['food', 'energy', 'materials'] as const).map((resource) => (
            <Input
              key={resource}
              label={resource[0]!.toUpperCase() + resource.slice(1)}
              type="number"
              min={-100}
              max={1000}
              value={form.consumption_modifiers[resource]}
              onChange={(e) => setModifier('consumption_modifiers', resource, intValue(e.target.value))}
            />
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

import { useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { api, errorMessage } from '../api/client';
import type { FactionInput, RelationshipInput, Rules } from '../api/types';
import { EventForm } from '../components/EventForm';
import { FactionForm, emptyFaction } from '../components/FactionForm';
import { RuleEditor } from '../components/ConditionEditor';
import { useToast } from '../components/Toast';
import {
  Badge,
  Button,
  Card,
  InlineError,
  Input,
  Modal,
  PageHeader,
  Select,
  Textarea,
} from '../components/ui';
import { defaultRules } from '../lib/defaults';
import { formatNumber, formatSigned } from '../lib/format';
import type { EventInput } from '../api/types';

const steps = ['Basics', 'Factions', 'Relationships', 'Rules', 'Events', 'Review'];

export function UniverseWizardPage() {
  const navigate = useNavigate();
  const { notify } = useToast();
  const [step, setStep] = useState(0);
  const [name, setName] = useState('');
  const [description, setDescription] = useState('');
  const [seed, setSeed] = useState(42);
  const [factions, setFactions] = useState<FactionInput[]>([]);
  const [relationships, setRelationships] = useState<RelationshipInput[]>([]);
  const [rules, setRules] = useState<Rules>(() => defaultRules());
  const [events, setEvents] = useState<EventInput[]>([]);
  const [factionModalOpen, setFactionModalOpen] = useState(false);
  const [editingIndex, setEditingIndex] = useState<number | null>(null);
  const [eventModalOpen, setEventModalOpen] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [relSource, setRelSource] = useState('');
  const [relTarget, setRelTarget] = useState('');
  const [relScore, setRelScore] = useState(0);

  const factionIds = factions.map((f) => f.stable_id);

  const validateStep = (index: number): string | null => {
    if (index === 0) {
      if (!name.trim()) return 'Universe name is required.';
      if (name.length > 120) return 'Name must be at most 120 characters.';
    }
    if (index === 1) {
      if (factions.length === 0) return 'Add at least one faction before continuing.';
    }
    if (index === 2) {
      for (const r of relationships) {
        if (r.source === r.target) return 'Relationship source and target must differ.';
      }
    }
    return null;
  };

  const goNext = () => {
    const v = validateStep(step);
    if (v) {
      setError(v);
      return;
    }
    setError(null);
    if (step === 1) {
      const first = factionIds[0] ?? '';
      const second = factionIds[1] ?? first;
      setRelSource(first);
      setRelTarget(second);
    }
    setStep((s) => Math.min(s + 1, steps.length - 1));
  };

  const goBack = () => {
    setError(null);
    setStep((s) => Math.max(s - 1, 0));
  };

  const saveFaction = async (input: FactionInput) => {
    if (editingIndex === null) {
      if (factions.some((f) => f.stable_id === input.stable_id)) {
        throw new Error(`Faction stable ID "${input.stable_id}" already exists.`);
      }
      setFactions((prev) => [...prev, input]);
    } else {
      setFactions((prev) => prev.map((f, i) => (i === editingIndex ? input : f)));
    }
    setFactionModalOpen(false);
    setEditingIndex(null);
  };

  const removeFaction = (index: number) => {
    const removed = factions[index];
    if (!removed) return;
    setFactions((prev) => prev.filter((_, i) => i !== index));
    setRelationships((prev) => prev.filter((r) => r.source !== removed.stable_id && r.target !== removed.stable_id));
  };

  const addRelationship = () => {
    if (!relSource || !relTarget) {
      setError('Choose source and target factions.');
      return;
    }
    if (relSource === relTarget) {
      setError('Relationship source and target must differ.');
      return;
    }
    if (relationships.some((r) => r.source === relSource && r.target === relTarget)) {
      setError('This directed relationship already exists.');
      return;
    }
    if (!Number.isInteger(relScore) || relScore < -100 || relScore > 100) {
      setError('Relationship score must be an integer between -100 and 100.');
      return;
    }
    setError(null);
    setRelationships((prev) => [...prev, { source: relSource, target: relTarget, score: relScore }]);
  };

  const submit = async () => {
    for (let i = 0; i < steps.length - 1; i++) {
      const v = validateStep(i);
      if (v) {
        setStep(i);
        setError(v);
        return;
      }
    }
    setSubmitting(true);
    setError(null);
    try {
      const created = await api.universes.create({
        name: name.trim(),
        description: description.trim(),
        seed,
        rules,
        factions,
        relationships,
        events,
      });
      notify(`Created universe "${created.name}"`, 'success');
      navigate(`/universes/${created.id}`);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="mx-auto max-w-4xl">
      <PageHeader
        eyebrow="Universe creation"
        title="Forge a new universe"
        description="Define the starting civilizations, their diplomatic bonds, and the deterministic laws that govern evolution."
        actions={
          <Link to="/">
            <Button variant="outline">Cancel</Button>
          </Link>
        }
      />

      <ol className="mb-6 flex flex-wrap gap-2" aria-label="Wizard steps">
        {steps.map((label, index) => (
          <li key={label} className="flex items-center gap-2">
            <button
              type="button"
              onClick={() => {
                if (index < step) setStep(index);
              }}
              disabled={index > step}
              aria-current={index === step ? 'step' : undefined}
              className={`inline-flex items-center gap-2 rounded-full px-3 py-1.5 text-xs font-medium transition ${
                index === step
                  ? 'bg-brand-600 text-white'
                  : index < step
                    ? 'bg-brand-50 text-brand-700 hover:bg-brand-100 dark:bg-brand-900/40 dark:text-brand-200'
                    : 'bg-slate-100 text-slate-400 dark:bg-slate-800 dark:text-slate-500'
              }`}
            >
              <span className="flex h-5 w-5 items-center justify-center rounded-full bg-white/20 text-[10px] font-bold">
                {index + 1}
              </span>
              {label}
            </button>
            {index < steps.length - 1 && <span className="text-slate-300 dark:text-slate-700">·</span>}
          </li>
        ))}
      </ol>

      <Card className="space-y-3">
        <InlineError message={error} />

        {step === 0 && (
          <div className="space-y-4">
            <h2 className="text-lg font-semibold">Universe basics</h2>
            <Input
              label="Name"
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="The Ten Thousand Suns"
              maxLength={120}
              required
            />
            <Textarea
              label="Description"
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              placeholder="A short premise for this universe…"
            />
            <Input
              label="Simulation seed"
              type="number"
              value={seed}
              hint="Deterministic seed for seeded randomness (e.g. probabilistic events). Same seed and inputs always produce the same history."
              onChange={(e) => setSeed(Number(e.target.value) || 0)}
            />
          </div>
        )}

        {step === 1 && (
          <div className="space-y-4">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div>
                <h2 className="text-lg font-semibold">Factions</h2>
                <p className="text-sm text-slate-500 dark:text-slate-400">
                  Civilizations or factions starting at tick 0. Define resources, technology, stability, and modifiers.
                </p>
              </div>
              <Button
                onClick={() => {
                  setEditingIndex(null);
                  setFactionModalOpen(true);
                }}
              >
                + Add faction
              </Button>
            </div>
            {factions.length === 0 ? (
              <div className="rounded-xl border border-dashed p-8 text-center text-sm text-slate-500 dark:text-slate-400">
                No factions yet. Add at least one civilization to begin.
              </div>
            ) : (
              <ul className="space-y-2">
                {factions.map((f, index) => (
                  <li key={f.stable_id} className="flex flex-wrap items-center justify-between gap-3 rounded-lg border p-3">
                    <div className="min-w-0">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="font-semibold">{f.name || 'Unnamed'}</span>
                        <Badge tone="info">{f.stable_id}</Badge>
                      </div>
                      <p className="mt-1 text-xs text-slate-500 dark:text-slate-400">
                        Pop {formatNumber(f.population)} · Food {formatNumber(f.food)} · Energy {formatNumber(f.energy)} · Materials{' '}
                        {formatNumber(f.materials)} · Tech {f.technology} · Stability {f.stability}
                      </p>
                    </div>
                    <div className="flex gap-1.5">
                      <Button
                        size="sm"
                        variant="outline"
                        onClick={() => {
                          setEditingIndex(index);
                          setFactionModalOpen(true);
                        }}
                      >
                        Edit
                      </Button>
                      <Button size="sm" variant="ghost" className="text-rose-600 dark:text-rose-400" onClick={() => removeFaction(index)}>
                        Remove
                      </Button>
                    </div>
                  </li>
                ))}
              </ul>
            )}
          </div>
        )}

        {step === 2 && (
          <div className="space-y-4">
            <h2 className="text-lg font-semibold">Diplomatic relationships</h2>
            <p className="text-sm text-slate-500 dark:text-slate-400">
              Directed relationships between factions. Score ranges from -100 (hostility) to 100 (cooperation); status is derived from the sign.
            </p>
            {factions.length < 2 ? (
              <p className="rounded-lg border border-dashed p-4 text-sm text-slate-500 dark:text-slate-400">
                Add at least two factions to create diplomatic relationships.
              </p>
            ) : (
              <div className="grid items-end gap-3 rounded-lg border p-3 sm:grid-cols-4">
                <Select label="Source" value={relSource} onChange={(e) => setRelSource(e.target.value)}>
                  {factionIds.map((id) => (
                    <option key={id} value={id}>
                      {id}
                    </option>
                  ))}
                </Select>
                <Select label="Target" value={relTarget} onChange={(e) => setRelTarget(e.target.value)}>
                  {factionIds.map((id) => (
                    <option key={id} value={id}>
                      {id}
                    </option>
                  ))}
                </Select>
                <Input
                  label="Score (-100 to 100)"
                  type="number"
                  min={-100}
                  max={100}
                  value={relScore}
                  onChange={(e) => setRelScore(Number(e.target.value) || 0)}
                />
                <Button onClick={addRelationship}>Add relationship</Button>
              </div>
            )}
            {relationships.length === 0 ? (
              <p className="text-sm text-slate-500 dark:text-slate-400">No relationships configured.</p>
            ) : (
              <ul className="space-y-2">
                {relationships.map((r, index) => (
                  <li key={`${r.source}-${r.target}`} className="flex flex-wrap items-center justify-between gap-3 rounded-lg border p-3 text-sm">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="font-medium">{r.source}</span>
                      <span className="text-slate-400">→</span>
                      <span className="font-medium">{r.target}</span>
                      <Badge tone={r.score > 0 ? 'success' : r.score < 0 ? 'danger' : 'neutral'}>
                        {r.score > 0 ? 'cooperation' : r.score < 0 ? 'hostility' : 'neutral'} {formatSigned(r.score)}
                      </Badge>
                    </div>
                    <button
                      type="button"
                      className="text-xs text-rose-600 hover:underline dark:text-rose-400"
                      onClick={() => setRelationships((prev) => prev.filter((_, i) => i !== index))}
                    >
                      Remove
                    </button>
                  </li>
                ))}
              </ul>
            )}
          </div>
        )}

        {step === 3 && (
          <div className="space-y-4">
            <div>
              <h2 className="text-lg font-semibold">Simulation rules</h2>
              <p className="text-sm text-slate-500 dark:text-slate-400">
                Tune resource rates and add declarative conditional rules. No code is executed — rules are validated data.
              </p>
            </div>
            <RuleEditor rules={rules} onChange={setRules} factionIds={factionIds} />
          </div>
        )}

        {step === 4 && (
          <div className="space-y-4">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div>
                <h2 className="text-lg font-semibold">Initial events</h2>
                <p className="text-sm text-slate-500 dark:text-slate-400">
                  Optional scheduled or conditional events to attach to the root timeline at tick 0.
                </p>
              </div>
              <Button variant="outline" onClick={() => setEventModalOpen(true)}>
                + Add event
              </Button>
            </div>
            {events.length === 0 ? (
              <p className="rounded-lg border border-dashed p-6 text-center text-sm text-slate-500 dark:text-slate-400">
                No initial events. You can add events later from any timeline workspace.
              </p>
            ) : (
              <ul className="space-y-2">
                {events.map((ev, index) => (
                  <li key={`${ev.id}-${index}`} className="flex flex-wrap items-center justify-between gap-3 rounded-lg border p-3">
                    <div>
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="font-medium">{ev.name}</span>
                        <Badge tone={ev.trigger_type === 'scheduled' ? 'info' : 'purple'}>{ev.trigger_type}</Badge>
                        <Badge>{ev.id}</Badge>
                      </div>
                      <p className="mt-1 text-xs text-slate-500 dark:text-slate-400">
                        {ev.trigger_type === 'scheduled'
                          ? `Executes at tick ${ev.scheduled_tick}${ev.repeat_every ? `, repeats every ${ev.repeat_every} ticks` : ' (one-time)'}`
                          : `Conditional ${ev.one_time ? 'one-time' : 'repeatable'} event`}
                      </p>
                    </div>
                    <Button
                      size="sm"
                      variant="ghost"
                      className="text-rose-600 dark:text-rose-400"
                      onClick={() => setEvents((prev) => prev.filter((_, i) => i !== index))}
                    >
                      Remove
                    </Button>
                  </li>
                ))}
              </ul>
            )}
          </div>
        )}

        {step === 5 && (
          <div className="space-y-4">
            <h2 className="text-lg font-semibold">Review & create</h2>
            <dl className="grid gap-3 sm:grid-cols-2">
              <div className="rounded-lg border p-3">
                <dt className="text-xs uppercase tracking-wide text-slate-400">Name</dt>
                <dd className="mt-1 font-medium">{name}</dd>
                {description && <dd className="mt-1 text-sm text-slate-500 dark:text-slate-400">{description}</dd>}
              </div>
              <div className="rounded-lg border p-3">
                <dt className="text-xs uppercase tracking-wide text-slate-400">Seed & schema</dt>
                <dd className="mt-1 font-mono text-sm">seed {formatNumber(seed)} · schema v1</dd>
              </div>
              <div className="rounded-lg border p-3">
                <dt className="text-xs uppercase tracking-wide text-slate-400">Factions</dt>
                <dd className="mt-1 text-sm">{factions.length} faction(s): {factions.map((f) => f.name).join(', ') || '—'}</dd>
              </div>
              <div className="rounded-lg border p-3">
                <dt className="text-xs uppercase tracking-wide text-slate-400">Relationships</dt>
                <dd className="mt-1 text-sm">{relationships.length} directed relationship(s)</dd>
              </div>
              <div className="rounded-lg border p-3">
                <dt className="text-xs uppercase tracking-wide text-slate-400">Conditional rules</dt>
                <dd className="mt-1 text-sm">{rules.conditional_rules?.length ?? 0} rule(s)</dd>
              </div>
              <div className="rounded-lg border p-3">
                <dt className="text-xs uppercase tracking-wide text-slate-400">Initial events</dt>
                <dd className="mt-1 text-sm">{events.length} event(s)</dd>
              </div>
            </dl>
            <p className="text-xs text-slate-500 dark:text-slate-400">
              The root timeline and a committed tick-0 snapshot are created automatically. Identical inputs and seed always reproduce identical hashes.
            </p>
          </div>
        )}

        <div className="flex justify-between gap-2 border-t pt-4">
          <Button variant="outline" onClick={goBack} disabled={step === 0 || submitting}>
            Back
          </Button>
          {step < steps.length - 1 ? (
            <Button onClick={goNext}>Next</Button>
          ) : (
            <Button onClick={() => void submit()} loading={submitting}>
              Create universe
            </Button>
          )}
        </div>
      </Card>

      <Modal
        open={factionModalOpen}
        title={editingIndex === null ? 'Add faction' : 'Edit faction'}
        onClose={() => {
          setFactionModalOpen(false);
          setEditingIndex(null);
        }}
        size="lg"
      >
        <FactionForm
          initial={editingIndex === null ? { ...emptyFaction } : factions[editingIndex]}
          editing={editingIndex !== null}
          submitLabel={editingIndex === null ? 'Add faction' : 'Save changes'}
          onSubmit={saveFaction}
          onCancel={() => {
            setFactionModalOpen(false);
            setEditingIndex(null);
          }}
        />
      </Modal>

      <Modal
        open={eventModalOpen}
        title="Add initial event"
        onClose={() => setEventModalOpen(false)}
        size="xl"
      >
        <EventForm
          factionIds={factionIds}
          currentTick={0}
          submitLabel="Add event"
          onCancel={() => setEventModalOpen(false)}
          onSubmit={async (payload) => {
            if (events.some((e) => e.id === payload.id)) {
              throw new Error(`An event with ID "${payload.id}" already exists.`);
            }
            setEvents((prev) => [...prev, payload]);
            setEventModalOpen(false);
          }}
        />
      </Modal>
    </div>
  );
}

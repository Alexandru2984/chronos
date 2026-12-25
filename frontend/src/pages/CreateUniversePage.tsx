import { useState, type FormEvent } from 'react';
import { useNavigate } from 'react-router-dom';
import { api } from '../api/client';
import { FactionEditor } from '../components/FactionEditor';
import { RelationshipEditor } from '../components/RelationshipEditor';
import { RulesEditor } from '../components/RulesEditor';
import { Alert, Field, Panel } from '../components/ui';
import { defaultRules, defaultUniverseDefinition } from '../utils/defaults';
import type { UniverseDefinition } from '../types';

const STEPS = ['Basics', 'Factions', 'Diplomacy & rules', 'Review'];

export function CreateUniversePage() {
  const [step, setStep] = useState(0);
  const [def, setDef] = useState<UniverseDefinition>(defaultUniverseDefinition);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const navigate = useNavigate();

  const submit = async (e?: FormEvent) => {
    e?.preventDefault();
    setError('');
    if (!def.name.trim()) {
      setStep(0);
      setError('A universe name is required.');
      return;
    }
    const ids = new Set(def.factions.map((f) => f.id));
    if (ids.size !== def.factions.length || def.factions.some((f) => !f.id)) {
      setStep(1);
      setError('Faction identifiers must be non-empty and unique.');
      return;
    }
    setBusy(true);
    try {
      const res = await api.createUniverse(def);
      navigate(`/universes/${res.universe.id}`);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not create universe');
    } finally {
      setBusy(false);
    }
  };

  const loadTemplate = () => {
    setDef({
      name: 'Three Civilizations',
      description: 'A balanced starting point with three civilizations, limited resources and distinct diplomatic ties.',
      seed: 31415,
      factions: [
        { id: 'sol', name: 'Solarian Collective', description: 'Industrial explorers', population: 120, food: 140, energy: 110, materials: 90, technology: 20, stability: 540, production_modifiers: { food: 0, energy: 0, materials: 0 }, consumption_modifiers: { food: 0, energy: 0, materials: 0 } },
        { id: 'ves', name: 'Vesper League', description: 'Maritime traders', population: 90, food: 110, energy: 80, materials: 120, technology: 15, stability: 480, production_modifiers: { food: 100, energy: 0, materials: 0 }, consumption_modifiers: { food: 0, energy: 0, materials: 0 } },
        { id: 'khar', name: 'Khar Dominion', description: 'Resource-rich autocracy', population: 150, food: 80, energy: 170, materials: 140, technology: 8, stability: 400, production_modifiers: { food: 0, energy: 0, materials: 100 }, consumption_modifiers: { food: 0, energy: 0, materials: 0 } },
      ],
      relationships: [
        { source_faction_id: 'sol', target_faction_id: 'ves', score: 35, status: 'cooperation' },
        { source_faction_id: 'sol', target_faction_id: 'khar', score: -20, status: 'hostility' },
        { source_faction_id: 'ves', target_faction_id: 'khar', score: 0, status: 'neutral' },
      ],
      rules: defaultRules(),
      events: [],
    });
    setError('');
  };

  return (
    <form onSubmit={(e) => void submit(e)}>
      <div className="flex flex-wrap items-center justify-between gap-3 mb-6">
        <div>
          <h1 className="text-2xl font-bold">Create a universe</h1>
          <p className="text-sm mt-1" style={{ color: 'var(--muted)' }}>Define the initial state, laws and seed of a new world.</p>
        </div>
        <button type="button" className="ch-btn text-xs" onClick={loadTemplate}>Load 3-civilization template</button>
      </div>
      <div className="flex flex-wrap gap-2 mb-6">
        {STEPS.map((label, i) => (
          <button
            key={label}
            type="button"
            onClick={() => setStep(i)}
            className="ch-btn text-xs"
            style={{ background: step === i ? 'var(--accent-soft)' : undefined, borderColor: step === i ? 'var(--accent)' : undefined }}
          >
            {i + 1}. {label}
          </button>
        ))}
      </div>
      {error && <div className="mb-4"><Alert kind="error">{error}</Alert></div>}

      {step === 0 && (
        <Panel className="space-y-4 max-w-2xl">
          <Field label="Universe name" htmlFor="uni-name">
            <input id="uni-name" className="ch-input" value={def.name} onChange={(e) => setDef({ ...def, name: e.target.value })} placeholder="e.g. The Shattered Expanse" required />
          </Field>
          <Field label="Description" htmlFor="uni-desc">
            <textarea id="uni-desc" className="ch-textarea" rows={3} value={def.description} onChange={(e) => setDef({ ...def, description: e.target.value })} />
          </Field>
          <Field label="Simulation seed" hint="Fixed integer seed for the deterministic PRNG state." htmlFor="uni-seed">
            <input id="uni-seed" type="number" className="ch-input w-48" value={def.seed} onChange={(e) => setDef({ ...def, seed: Math.trunc(Number(e.target.value) || 0) })} />
          </Field>
        </Panel>
      )}
      {step === 1 && <FactionEditor factions={def.factions} onChange={(factions) => setDef({ ...def, factions })} />}
      {step === 2 && (
        <div className="space-y-5">
          <RelationshipEditor factions={def.factions} relationships={def.relationships} onChange={(relationships) => setDef({ ...def, relationships })} />
          <RulesEditor rules={def.rules} factions={def.factions} onChange={(rules) => setDef({ ...def, rules })} />
        </div>
      )}
      {step === 3 && (
        <Panel className="space-y-3">
          <h2 className="text-lg font-bold">Review</h2>
          <p><strong>Name:</strong> {def.name}</p>
          <p><strong>Seed:</strong> {def.seed}</p>
          <p><strong>Factions:</strong> {def.factions.length} — {def.factions.map((f) => `${f.name} (pop ${f.population})`).join(', ') || 'none'}</p>
          <p><strong>Relationships:</strong> {def.relationships.length}</p>
          <p><strong>Initial events:</strong> {def.events.length}</p>
          <p className="text-xs" style={{ color: 'var(--muted)' }}>A root timeline at tick 0 will be created automatically.</p>
        </Panel>
      )}

      <div className="flex justify-between mt-6">
        <button type="button" className="ch-btn" onClick={() => setStep(Math.max(0, step - 1))} disabled={step === 0}>Back</button>
        {step < STEPS.length - 1 ? (
          <button type="button" className="ch-btn ch-btn-primary" onClick={() => setStep(step + 1)}>Next</button>
        ) : (
          <button type="submit" className="ch-btn ch-btn-primary" disabled={busy}>{busy ? 'Creating…' : 'Create universe'}</button>
        )}
      </div>
    </form>
  );
}

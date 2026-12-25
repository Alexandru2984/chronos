import { useState, type FormEvent } from 'react';
import { useNavigate } from 'react-router-dom';
import { api } from '../api/client';
import type { Definition, Universe } from '../api/types';
import { EventListEditor } from '../components/EventEditor';
import { FactionEditor } from '../components/FactionEditor';
import { RelationshipEditor } from '../components/RelationshipEditor';
import { ParamsEditor, RulesEditor } from '../components/RulesEditor';
import { Button, ErrorBanner, IntField, PageHeader, SelectField, TextAreaField, TextField } from '../components/ui';
import { emptyDefinition, exampleDefinition, pruneReferences } from '../lib/definition';

const STEPS = ['Basics', 'Factions', 'Diplomacy', 'Rules', 'Events', 'Review'];

export default function WizardPage() {
  const [step, setStep] = useState(0);
  const [name, setName] = useState('');
  const [description, setDescription] = useState('');
  const [seed, setSeed] = useState(1);
  const [template, setTemplate] = useState('blank');
  const [definition, setDefinition] = useState<Definition>(emptyDefinition);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>();
  const navigate = useNavigate();

  const update = (changes: Partial<Definition>) => setDefinition((d) => pruneReferences({ ...d, ...changes }));
  const chooseTemplate = (value: string) => {
    setTemplate(value);
    setDefinition(value === 'example' ? exampleDefinition() : emptyDefinition());
  };

  const next = (event: FormEvent) => {
    event.preventDefault();
    setStep((s) => Math.min(s + 1, STEPS.length - 1));
  };
  const create = async () => {
    setBusy(true);
    setError(undefined);
    try {
      const universe = await api.post<Universe>('/universes', { name, description, seed, definition });
      navigate(`/universes/${universe.id}`);
    } catch (failure) {
      setError(failure);
      setBusy(false);
    }
  };

  const back = step > 0 && <Button onClick={() => setStep(step - 1)}>Back</Button>;
  const footer = (
    <div className="mt-5 flex justify-between gap-2">
      <div>{back}</div>
      <Button variant="primary" onClick={() => setStep(step + 1)}>
        Continue
      </Button>
    </div>
  );

  return (
    <>
      <PageHeader title="New universe">Define the starting point. You can change it later.</PageHeader>
      <ol className="mb-5 flex flex-wrap gap-2" aria-label="Progress">
        {STEPS.map((label, index) => (
          <li key={label}>
            <button
              type="button"
              aria-current={index === step ? 'step' : undefined}
              disabled={!name.trim() && index > 0}
              onClick={() => setStep(index)}
              className={`cursor-pointer rounded-full border px-3 py-1 text-sm disabled:cursor-not-allowed disabled:opacity-50 ${
                index === step ? 'border-accent bg-accent-soft font-medium' : 'border-line text-muted'
              }`}
            >
              {index + 1}. {label}
            </button>
          </li>
        ))}
      </ol>

      {step === 0 && (
        <form onSubmit={next} className="card max-w-xl space-y-4">
          <TextField label="Universe name" required maxLength={100} value={name} onChange={(e) => setName(e.target.value)} />
          <TextAreaField label="Description" maxLength={2000} value={description} onChange={(e) => setDescription(e.target.value)} />
          <IntField label="Simulation seed" hint="The same seed and inputs always produce the same history" min={-9007199254740991} max={9007199254740991} value={seed} onChange={setSeed} />
          <SelectField label="Starting point" value={template} onChange={(e) => chooseTemplate(e.target.value)} hint="Choosing again replaces what you have entered in later steps">
            <option value="blank">Blank universe</option>
            <option value="example">Example: three rival civilizations</option>
          </SelectField>
          <div className="flex justify-end">
            <Button type="submit" variant="primary">
              Continue
            </Button>
          </div>
        </form>
      )}
      {step === 1 && (
        <>
          <FactionEditor factions={definition.factions} onChange={(factions) => update({ factions })} />
          {footer}
        </>
      )}
      {step === 2 && (
        <>
          <RelationshipEditor factions={definition.factions} relationships={definition.relationships} onChange={(relationships) => update({ relationships })} />
          {footer}
        </>
      )}
      {step === 3 && (
        <div className="space-y-5">
          <section className="card">
            <h2 className="mb-3 font-semibold">Resources and population</h2>
            <ParamsEditor value={definition.params} onChange={(params) => update({ params })} />
          </section>
          <RulesEditor rules={definition.rules} factions={definition.factions} onChange={(rules) => update({ rules })} />
          {footer}
        </div>
      )}
      {step === 4 && (
        <>
          <EventListEditor events={definition.events} factions={definition.factions} onChange={(events) => update({ events })} />
          {footer}
        </>
      )}
      {step === 5 && (
        <div className="space-y-4">
          <dl className="card grid grid-cols-2 gap-3 text-sm sm:grid-cols-4">
            {[
              ['Factions', definition.factions.length],
              ['Relationships', definition.relationships.length],
              ['Rules', definition.rules.length],
              ['Events', definition.events.length],
            ].map(([label, count]) => (
              <div key={label}>
                <dt className="text-muted">{label}</dt>
                <dd className="text-xl font-semibold">{count}</dd>
              </div>
            ))}
          </dl>
          <p className="text-sm">
            <strong>{name}</strong> · seed {seed}
          </p>
          <ErrorBanner error={error} />
          <div className="flex justify-between gap-2">
            {back}
            <Button variant="primary" busy={busy} onClick={create}>
              Create universe
            </Button>
          </div>
        </div>
      )}
    </>
  );
}

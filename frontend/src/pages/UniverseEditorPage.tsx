import { useEffect, useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { api } from '../api/client';
import type { Definition, Universe } from '../api/types';
import { EventListEditor } from '../components/EventEditor';
import { FactionEditor } from '../components/FactionEditor';
import { RelationshipEditor } from '../components/RelationshipEditor';
import { ParamsEditor, RulesEditor } from '../components/RulesEditor';
import { Button, ErrorBanner, IntField, Loading, PageHeader, Tabs, TabPanel, TextAreaField, TextField } from '../components/ui';
import { emptyDefinition, pruneReferences } from '../lib/definition';
import { useLoad } from '../lib/useLoad';

interface Draft {
  name: string;
  description: string;
  seed: number;
  definition: Definition;
  revision: number;
}

const toDraft = (u: Universe): Draft => ({
  name: u.name,
  description: u.description,
  seed: u.seed,
  revision: u.revision,
  definition: u.definition ?? emptyDefinition(),
});

export default function UniverseEditorPage() {
  const { id = '' } = useParams();
  const { data, error, reload } = useLoad(`universe:${id}`, (signal) => api.get<Universe>(`/universes/${id}`, signal));
  const [draft, setDraft] = useState<Draft>();
  const [dirty, setDirty] = useState(false);
  const [tab, setTab] = useState('factions');
  const [busy, setBusy] = useState(false);
  const [saved, setSaved] = useState(false);
  const [saveError, setSaveError] = useState<unknown>();

  useEffect(() => {
    if (data) {
      setDraft(toDraft(data));
      setDirty(false);
    }
  }, [data]);

  useEffect(() => {
    if (!dirty) return;
    const warn = (e: BeforeUnloadEvent) => e.preventDefault();
    window.addEventListener('beforeunload', warn);
    return () => window.removeEventListener('beforeunload', warn);
  }, [dirty]);

  if (error) return <ErrorBanner error={error} onRetry={reload} />;
  if (!data || !draft) return <Loading />;
  if (data.role !== 'owner' || data.archivedAt) {
    return (
      <ErrorBanner error={new Error(data.archivedAt ? 'Restore this universe before editing it.' : 'You have read-only access to this universe.')} />
    );
  }

  const change = (changes: Partial<Draft>) => {
    setDraft({ ...draft, ...changes });
    setDirty(true);
    setSaved(false);
  };
  const define = (changes: Partial<Definition>) => change({ definition: pruneReferences({ ...draft.definition, ...changes }) });
  const save = async () => {
    setBusy(true);
    setSaveError(undefined);
    try {
      const updated = await api.patch<Universe>(`/universes/${id}`, draft);
      setDraft(toDraft(updated));
      setDirty(false);
      setSaved(true);
    } catch (failure) {
      setSaveError(failure);
    } finally {
      setBusy(false);
    }
  };
  const { definition } = draft;

  return (
    <>
      <PageHeader
        title={`Edit ${data.name}`}
        actions={
          <>
            <Link className="self-center text-sm text-accent underline" to={`/universes/${id}`}>
              Back to universe
            </Link>
            <Button variant="primary" busy={busy} disabled={!dirty} onClick={save}>
              Save changes
            </Button>
          </>
        }
      >
        Changes apply to new root timelines and to roots that have not yet advanced, branched or been customized. Recorded
        history never changes.
      </PageHeader>
      <div className="mb-3 space-y-2">
        <ErrorBanner error={saveError} />
        <p role="status" className="text-sm text-good">
          {saved ? 'Saved.' : ''}
        </p>
      </div>
      <Tabs
        active={tab}
        onChange={setTab}
        tabs={[
          { id: 'general', label: 'General' },
          { id: 'factions', label: `Factions (${definition.factions.length})` },
          { id: 'diplomacy', label: 'Diplomacy' },
          { id: 'rules', label: 'Rules' },
          { id: 'events', label: `Events (${definition.events.length})` },
        ]}
      />
      <TabPanel id="general" active={tab}>
        <div className="card max-w-xl space-y-4">
          <TextField label="Universe name" maxLength={100} value={draft.name} onChange={(e) => change({ name: e.target.value })} />
          <TextAreaField label="Description" maxLength={2000} value={draft.description} onChange={(e) => change({ description: e.target.value })} />
          <IntField label="Simulation seed" min={-9007199254740991} max={9007199254740991} value={draft.seed} onChange={(seed) => change({ seed })} />
        </div>
      </TabPanel>
      <TabPanel id="factions" active={tab}>
        <FactionEditor factions={definition.factions} onChange={(factions) => define({ factions })} />
      </TabPanel>
      <TabPanel id="diplomacy" active={tab}>
        <RelationshipEditor factions={definition.factions} relationships={definition.relationships} onChange={(relationships) => define({ relationships })} />
      </TabPanel>
      <TabPanel id="rules" active={tab}>
        <div className="space-y-5">
          <section className="card">
            <h2 className="mb-3 font-semibold">Resources and population</h2>
            <ParamsEditor value={definition.params} onChange={(params) => define({ params })} />
          </section>
          <RulesEditor rules={definition.rules} factions={definition.factions} onChange={(rules) => define({ rules })} />
        </div>
      </TabPanel>
      <TabPanel id="events" active={tab}>
        <EventListEditor events={definition.events} factions={definition.factions} onChange={(events) => define({ events })} />
      </TabPanel>
    </>
  );
}

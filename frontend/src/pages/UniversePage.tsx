import { useCallback, useEffect, useState, type FormEvent } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { api, errorMessage } from '../api/client';
import type {
  Faction,
  FactionInput,
  Relationship,
  Rules,
  Share,
  Timeline,
  UniverseDetail,
} from '../api/types';
import { FactionForm } from '../components/FactionForm';
import { RuleEditor } from '../components/ConditionEditor';
import { TimelineGraph } from '../components/TimelineGraph';
import { useToast } from '../components/Toast';
import {
  Badge,
  Button,
  Card,
  ConfirmDialog,
  EmptyState,
  ErrorState,
  InlineError,
  Input,
  LoadingState,
  Modal,
  PageHeader,
  Select,
  Textarea,
} from '../components/ui';
import { formatDate, formatNumber, formatSigned } from '../lib/format';

type Tab = 'timelines' | 'factions' | 'relationships' | 'rules' | 'export';

export function UniversePage() {
  const { id } = useParams<{ id: string }>();
  const navigate = useNavigate();
  const { notify } = useToast();
  const [detail, setDetail] = useState<UniverseDetail | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [tab, setTab] = useState<Tab>('timelines');
  const [rulesDraft, setRulesDraft] = useState<Rules | null>(null);

  const [metaOpen, setMetaOpen] = useState(false);
  const [metaName, setMetaName] = useState('');
  const [metaDescription, setMetaDescription] = useState('');
  const [metaSeed, setMetaSeed] = useState(0);
  const [metaError, setMetaError] = useState<string | null>(null);
  const [metaSaving, setMetaSaving] = useState(false);

  const [deleteOpen, setDeleteOpen] = useState(false);
  const [deleting, setDeleting] = useState(false);

  const [shareOpen, setShareOpen] = useState(false);
  const [shares, setShares] = useState<Share[]>([]);
  const [shareLabel, setShareLabel] = useState('');
  const [newSharePath, setNewSharePath] = useState<string | null>(null);
  const [shareBusy, setShareBusy] = useState(false);

  const [forkParent, setForkParent] = useState<Timeline | null>(null);
  const [forkName, setForkName] = useState('');
  const [forkDescription, setForkDescription] = useState('');
  const [forkTick, setForkTick] = useState(0);
  const [forkError, setForkError] = useState<string | null>(null);
  const [forkBusy, setForkBusy] = useState(false);
  const [deleteTimelineTarget, setDeleteTimelineTarget] = useState<Timeline | null>(null);

  const [factionModal, setFactionModal] = useState<{ mode: 'create' | 'edit'; faction?: Faction } | null>(null);
  const [deleteFactionTarget, setDeleteFactionTarget] = useState<Faction | null>(null);

  const [relModal, setRelModal] = useState<{ mode: 'create' | 'edit'; rel?: Relationship } | null>(null);
  const [relSource, setRelSource] = useState('');
  const [relTarget, setRelTarget] = useState('');
  const [relScore, setRelScore] = useState(0);
  const [relError, setRelError] = useState<string | null>(null);
  const [deleteRelTarget, setDeleteRelTarget] = useState<Relationship | null>(null);

  const [exportDoc, setExportDoc] = useState<string | null>(null);
  const [exportLoading, setExportLoading] = useState(false);
  const [rulesSaving, setRulesSaving] = useState(false);
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    if (!id) return;
    setLoading(true);
    setError(null);
    try {
      const data = await api.universes.get(id);
      setDetail(data);
      setRulesDraft(data.universe.rules);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setLoading(false);
    }
  }, [id]);

  useEffect(() => {
    void load();
  }, [load]);

  if (loading && !detail) return <LoadingState label="Loading universe…" />;
  if (error && !detail) return <ErrorState message={error} onRetry={() => void load()} />;
  if (!detail) return null;

  const { universe, factions, relationships, timelines } = detail;
  const root = timelines.find((t) => t.parent_timeline_id === null);
  const initialLocked =
    timelines.length > 1 || (root?.current_tick ?? 0) > 0 || universe.archived_at !== null;
  const rulesLockedOnly = timelines.length > 1 || (root?.current_tick ?? 0) > 0;
  const factionIds = factions.map((f) => f.stable_id);

  const openMeta = () => {
    setMetaName(universe.name);
    setMetaDescription(universe.description);
    setMetaSeed(universe.seed);
    setMetaError(null);
    setMetaOpen(true);
  };

  const saveMeta = async (e?: FormEvent) => {
    e?.preventDefault();
    setMetaError(null);
    setMetaSaving(true);
    try {
      const payload: { name: string; description: string; seed?: number } = {
        name: metaName.trim(),
        description: metaDescription,
      };
      if (!initialLocked && metaSeed !== universe.seed) payload.seed = metaSeed;
      await api.universes.patch(universe.id, payload);
      notify('Universe updated', 'success');
      setMetaOpen(false);
      await load();
    } catch (err) {
      setMetaError(errorMessage(err));
    } finally {
      setMetaSaving(false);
    }
  };

  const toggleArchive = async () => {
    setBusy(true);
    try {
      await api.universes.patch(universe.id, { archived: !universe.archived_at });
      notify(universe.archived_at ? 'Universe restored' : 'Universe archived', 'success');
      await load();
    } catch (err) {
      notify(errorMessage(err), 'error');
    } finally {
      setBusy(false);
    }
  };

  const duplicate = async () => {
    setBusy(true);
    try {
      const copy = await api.universes.duplicate(universe.id);
      notify(`Duplicated as "${copy.name}"`, 'success');
      navigate(`/universes/${copy.id}`);
    } catch (err) {
      notify(errorMessage(err), 'error');
    } finally {
      setBusy(false);
    }
  };

  const confirmDelete = async () => {
    setDeleting(true);
    try {
      await api.universes.delete(universe.id);
      notify(`Deleted "${universe.name}"`, 'success');
      navigate('/');
    } catch (err) {
      notify(errorMessage(err), 'error');
      setDeleting(false);
    }
  };

  const openShare = async () => {
    setShareOpen(true);
    setNewSharePath(null);
    try {
      setShares(await api.universes.shares.list(universe.id));
    } catch (err) {
      notify(errorMessage(err), 'error');
    }
  };

  const createShare = async () => {
    setShareBusy(true);
    try {
      const res = await api.universes.shares.create(universe.id, shareLabel.trim());
      setNewSharePath(`${window.location.origin}${res.path}`);
      setShareLabel('');
      setShares(await api.universes.shares.list(universe.id));
      notify('Read-only link created', 'success');
    } catch (err) {
      notify(errorMessage(err), 'error');
    } finally {
      setShareBusy(false);
    }
  };

  const revokeShare = async (shareId: string) => {
    try {
      await api.universes.shares.revoke(universe.id, shareId);
      setShares(await api.universes.shares.list(universe.id));
      notify('Share link revoked', 'success');
    } catch (err) {
      notify(errorMessage(err), 'error');
    }
  };

  const copyText = async (text: string) => {
    try {
      await navigator.clipboard.writeText(text);
      notify('Copied to clipboard', 'success');
    } catch {
      notify('Could not copy automatically — select and copy manually.', 'error');
    }
  };

  const openFork = (parent: Timeline) => {
    setForkParent(parent);
    setForkName(`${parent.name} branch`);
    setForkDescription('');
    setForkTick(parent.current_tick);
    setForkError(null);
  };

  const submitFork = async (e?: FormEvent) => {
    e?.preventDefault();
    if (!forkParent) return;
    setForkError(null);
    if (!forkName.trim()) {
      setForkError('Branch name is required.');
      return;
    }
    setForkBusy(true);
    try {
      const created = await api.timelines.fork(forkParent.id, {
        name: forkName.trim(),
        description: forkDescription,
        fork_tick: forkTick,
      });
      notify(`Created branch "${created.name}"`, 'success');
      setForkParent(null);
      navigate(`/timelines/${created.id}`);
    } catch (err) {
      setForkError(errorMessage(err));
    } finally {
      setForkBusy(false);
    }
  };

  const toggleTimelineArchive = async (t: Timeline) => {
    try {
      await api.timelines.patch(t.id, { archived: t.status !== 'archived' });
      notify(t.status === 'archived' ? 'Timeline restored' : 'Timeline archived', 'success');
      await load();
    } catch (err) {
      notify(errorMessage(err), 'error');
    }
  };

  const confirmDeleteTimeline = async () => {
    if (!deleteTimelineTarget) return;
    try {
      await api.timelines.delete(deleteTimelineTarget.id);
      notify(`Deleted timeline "${deleteTimelineTarget.name}"`, 'success');
      setDeleteTimelineTarget(null);
      await load();
    } catch (err) {
      notify(errorMessage(err), 'error');
      setDeleteTimelineTarget(null);
    }
  };

  const saveFaction = async (input: FactionInput) => {
    if (!factionModal) return;
    if (factionModal.mode === 'create') {
      await api.factions.create(universe.id, input);
    } else if (factionModal.faction) {
      await api.factions.update(factionModal.faction.id, input);
    }
    notify('Faction saved', 'success');
    setFactionModal(null);
    await load();
  };

  const confirmDeleteFaction = async () => {
    if (!deleteFactionTarget) return;
    try {
      await api.factions.delete(deleteFactionTarget.id);
      notify('Faction deleted', 'success');
      setDeleteFactionTarget(null);
      await load();
    } catch (err) {
      notify(errorMessage(err), 'error');
      setDeleteFactionTarget(null);
    }
  };

  const openRelCreate = () => {
    setRelSource(factionIds[0] ?? '');
    setRelTarget(factionIds[1] ?? factionIds[0] ?? '');
    setRelScore(0);
    setRelError(null);
    setRelModal({ mode: 'create' });
  };

  const openRelEdit = (rel: Relationship) => {
    setRelSource(rel.source);
    setRelTarget(rel.target);
    setRelScore(rel.score);
    setRelError(null);
    setRelModal({ mode: 'edit', rel });
  };

  const submitRel = async (e?: FormEvent) => {
    e?.preventDefault();
    setRelError(null);
    try {
      if (relModal?.mode === 'create') {
        await api.relationships.create(universe.id, { source: relSource, target: relTarget, score: relScore });
      } else if (relModal?.rel) {
        await api.relationships.update(relModal.rel.id, relScore);
      }
      notify('Relationship saved', 'success');
      setRelModal(null);
      await load();
    } catch (err) {
      setRelError(errorMessage(err));
    }
  };

  const confirmDeleteRel = async () => {
    if (!deleteRelTarget) return;
    try {
      await api.relationships.delete(deleteRelTarget.id);
      notify('Relationship deleted', 'success');
      setDeleteRelTarget(null);
      await load();
    } catch (err) {
      notify(errorMessage(err), 'error');
      setDeleteRelTarget(null);
    }
  };

  const saveRules = async () => {
    if (!rulesDraft) return;
    setRulesSaving(true);
    try {
      await api.universes.patch(universe.id, { rules: rulesDraft });
      notify('Simulation rules saved', 'success');
      await load();
    } catch (err) {
      notify(errorMessage(err), 'error');
    } finally {
      setRulesSaving(false);
    }
  };

  const loadExport = async () => {
    setExportLoading(true);
    try {
      const doc = await api.universes.export(universe.id);
      setExportDoc(JSON.stringify(doc, null, 2));
    } catch (err) {
      notify(errorMessage(err), 'error');
    } finally {
      setExportLoading(false);
    }
  };

  const downloadExport = async () => {
    try {
      const doc = exportDoc ? JSON.parse(exportDoc) : await api.universes.export(universe.id);
      const json = JSON.stringify(doc, null, 2);
      setExportDoc(json);
      const blob = new Blob([json], { type: 'application/json' });
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = `chronos-${universe.name.toLowerCase().replace(/[^a-z0-9]+/g, '-') || 'universe'}.json`;
      document.body.appendChild(a);
      a.click();
      a.remove();
      URL.revokeObjectURL(url);
      notify('Export downloaded', 'success');
    } catch (err) {
      notify(errorMessage(err), 'error');
    }
  };

  const tabs: Array<{ id: Tab; label: string; count?: number }> = [
    { id: 'timelines', label: 'Timelines', count: timelines.length },
    { id: 'factions', label: 'Factions', count: factions.length },
    { id: 'relationships', label: 'Relationships', count: relationships.length },
    { id: 'rules', label: 'Rules' },
    { id: 'export', label: 'Export' },
  ];

  return (
    <div>
      <PageHeader
        eyebrow={
          <Link to="/" className="hover:underline">
            ← All universes
          </Link>
        }
        title={
          <span className="inline-flex flex-wrap items-center gap-2">
            {universe.name}
            {universe.archived_at && <Badge tone="warning">Archived</Badge>}
          </span>
        }
        description={universe.description || 'No description.'}
        actions={
          <>
            <Button variant="outline" size="sm" onClick={openMeta}>
              Edit details
            </Button>
            <Button variant="outline" size="sm" onClick={() => void openShare()}>
              Share
            </Button>
            <Button variant="outline" size="sm" onClick={() => void duplicate()} loading={busy}>
              Duplicate
            </Button>
            <Button variant="outline" size="sm" onClick={() => void toggleArchive()} loading={busy}>
              {universe.archived_at ? 'Restore' : 'Archive'}
            </Button>
            <Button variant="ghost" size="sm" className="text-rose-600 dark:text-rose-400" onClick={() => setDeleteOpen(true)}>
              Delete
            </Button>
          </>
        }
      />

      <div className="mb-5 flex flex-wrap gap-x-6 gap-y-2 rounded-xl border bg-white px-4 py-3 text-xs text-slate-500 shadow-sm dark:bg-slate-900 dark:text-slate-400">
        <span>
          Seed <span className="font-mono text-slate-800 dark:text-slate-200">{formatNumber(universe.seed)}</span>
        </span>
        <span>
          Schema <span className="text-slate-800 dark:text-slate-200">v{universe.schema_version}</span>
        </span>
        <span>
          Created <span className="text-slate-800 dark:text-slate-200">{formatDate(universe.created_at)}</span>
        </span>
        <span>
          Modified <span className="text-slate-800 dark:text-slate-200">{formatDate(universe.updated_at)}</span>
        </span>
        <span>
          Root tick <span className="font-mono text-slate-800 dark:text-slate-200">{root?.current_tick ?? 0}</span>
        </span>
      </div>

      {rulesLockedOnly && (
        <div className="mb-5 rounded-lg border border-amber-200 bg-amber-50 px-4 py-3 text-sm text-amber-800 dark:border-amber-900 dark:bg-amber-950/40 dark:text-amber-200">
          Initial definition is locked after simulation starts. Duplicate the universe to edit initial factions, relationships, seed, or rules. Timeline rules can still be changed on a timeline before it advances beyond its base tick.
        </div>
      )}
      {universe.archived_at && (
        <div className="mb-5 rounded-lg border border-slate-200 bg-slate-100 px-4 py-3 text-sm text-slate-700 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-300">
          This universe is archived. Restore it to edit or simulate.
        </div>
      )}

      <div className="mb-5 flex gap-1 overflow-x-auto border-b" role="tablist" aria-label="Universe sections">
        {tabs.map((t) => (
          <button
            key={t.id}
            type="button"
            role="tab"
            aria-selected={tab === t.id}
            onClick={() => {
              setTab(t.id);
              if (t.id === 'export' && exportDoc === null) void loadExport();
            }}
            className={`whitespace-nowrap border-b-2 px-3 py-2 text-sm font-medium transition ${
              tab === t.id
                ? 'border-brand-600 text-brand-700 dark:border-brand-400 dark:text-brand-300'
                : 'border-transparent text-slate-500 hover:text-slate-800 dark:text-slate-400 dark:hover:text-slate-200'
            }`}
          >
            {t.label}
            {t.count !== undefined && <span className="ml-1.5 text-xs opacity-70">{t.count}</span>}
          </button>
        ))}
      </div>

      {tab === 'timelines' && (
        <div className="space-y-5">
          <Card>
            <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
              <div>
                <h2 className="text-base font-semibold">Timeline graph</h2>
                <p className="text-xs text-slate-500 dark:text-slate-400">
                  Click a node to open its workspace. Branches inherit the exact committed state at their fork tick.
                </p>
              </div>
              {root && (
                <Button size="sm" variant="outline" onClick={() => openFork(root)} disabled={universe.archived_at !== null || root.status !== 'active'}>
                  Branch from root (tick {root.current_tick})
                </Button>
              )}
            </div>
            <TimelineGraph timelines={timelines} onSelect={(timelineId) => navigate(`/timelines/${timelineId}`)} />
          </Card>
          <div className="space-y-2">
            {timelines.map((t) => {
              const parent = t.parent_timeline_id ? timelines.find((p) => p.id === t.parent_timeline_id) : null;
              return (
                <Card key={t.id} className="flex flex-col gap-3 py-4 sm:flex-row sm:items-center sm:justify-between">
                  <div className="min-w-0">
                    <div className="flex flex-wrap items-center gap-2">
                      <Link to={`/timelines/${t.id}`} className="truncate font-semibold hover:text-brand-600 dark:hover:text-brand-400">
                        {t.name}
                      </Link>
                      {t.parent_timeline_id === null && <Badge tone="info">Root</Badge>}
                      {t.status === 'archived' && <Badge tone="warning">Archived</Badge>}
                    </div>
                    <p className="mt-1 text-xs text-slate-500 dark:text-slate-400">
                      Tick <span className="font-mono">{t.current_tick}</span>
                      {parent ? <> · forked from {parent.name} at tick {t.fork_tick}</> : <> · started at tick 0</>}
                      {t.description ? ` · ${t.description}` : ''}
                    </p>
                  </div>
                  <div className="flex flex-wrap gap-1.5">
                    <Link to={`/timelines/${t.id}`}>
                      <Button size="sm">Open</Button>
                    </Link>
                    <Button size="sm" variant="outline" onClick={() => openFork(t)} disabled={universe.archived_at !== null || t.status !== 'active'}>
                      Fork
                    </Button>
                    <Button size="sm" variant="outline" onClick={() => void toggleTimelineArchive(t)}>
                      {t.status === 'archived' ? 'Restore' : 'Archive'}
                    </Button>
                    {t.parent_timeline_id !== null && (
                      <Button size="sm" variant="ghost" className="text-rose-600 dark:text-rose-400" onClick={() => setDeleteTimelineTarget(t)}>
                        Delete
                      </Button>
                    )}
                  </div>
                </Card>
              );
            })}
          </div>
        </div>
      )}

      {tab === 'factions' && (
        <div className="space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <p className="text-sm text-slate-500 dark:text-slate-400">
              Factions are first-class entities with resources, technology, stability, and production/consumption modifiers.
            </p>
            <Button
              onClick={() => setFactionModal({ mode: 'create' })}
              disabled={initialLocked || factions.length >= 100}
            >
              + Add faction
            </Button>
          </div>
          {factions.length === 0 ? (
            <EmptyState title="No factions" description="Add a faction to define the civilizations of this universe." />
          ) : (
            <div className="grid gap-4 lg:grid-cols-2">
              {factions.map((f) => (
                <Card key={f.id} className="space-y-3">
                  <div className="flex items-start justify-between gap-2">
                    <div>
                      <div className="flex flex-wrap items-center gap-2">
                        <h3 className="text-base font-semibold">{f.name}</h3>
                        <Badge tone="info">{f.stable_id}</Badge>
                      </div>
                      {f.description && <p className="mt-1 text-sm text-slate-500 dark:text-slate-400">{f.description}</p>}
                    </div>
                    <div className="flex gap-1">
                      <Button size="sm" variant="outline" onClick={() => setFactionModal({ mode: 'edit', faction: f })} disabled={initialLocked}>
                        Edit
                      </Button>
                      <Button size="sm" variant="ghost" className="text-rose-600 dark:text-rose-400" onClick={() => setDeleteFactionTarget(f)} disabled={initialLocked}>
                        Delete
                      </Button>
                    </div>
                  </div>
                  <dl className="grid grid-cols-2 gap-2 text-xs sm:grid-cols-3">
                    {[
                      ['Population', formatNumber(f.population)],
                      ['Food', formatNumber(f.food)],
                      ['Energy', formatNumber(f.energy)],
                      ['Materials', formatNumber(f.materials)],
                      ['Technology', `${f.technology} / 1000`],
                      ['Stability', `${f.stability} / 1000`],
                    ].map(([label, value]) => (
                      <div key={label} className="rounded-lg bg-slate-50 px-2.5 py-2 dark:bg-slate-800/60">
                        <dt className="text-slate-400">{label}</dt>
                        <dd className="mt-0.5 font-mono text-slate-800 dark:text-slate-100">{value}</dd>
                      </div>
                    ))}
                  </dl>
                  <div className="grid gap-2 text-xs sm:grid-cols-2">
                    <div className="rounded-lg border px-3 py-2">
                      <span className="font-medium text-slate-500 dark:text-slate-400">Production modifiers</span>
                      <div className="mt-1 font-mono">
                        food {formatSigned(f.production_modifiers.food)}% · energy {formatSigned(f.production_modifiers.energy)}% · materials {formatSigned(f.production_modifiers.materials)}%
                      </div>
                    </div>
                    <div className="rounded-lg border px-3 py-2">
                      <span className="font-medium text-slate-500 dark:text-slate-400">Consumption modifiers</span>
                      <div className="mt-1 font-mono">
                        food {formatSigned(f.consumption_modifiers.food)}% · energy {formatSigned(f.consumption_modifiers.energy)}% · materials {formatSigned(f.consumption_modifiers.materials)}%
                      </div>
                    </div>
                  </div>
                </Card>
              ))}
            </div>
          )}
        </div>
      )}

      {tab === 'relationships' && (
        <div className="space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <p className="text-sm text-slate-500 dark:text-slate-400">
              Directed diplomatic relationships. Score -100..100; positive = cooperation, negative = hostility, zero = neutral.
            </p>
            <Button onClick={openRelCreate} disabled={initialLocked || factions.length < 2}>
              + Add relationship
            </Button>
          </div>
          {relationships.length === 0 ? (
            <EmptyState title="No relationships" description="Add a diplomatic relationship between two factions." />
          ) : (
            <div className="card overflow-x-auto">
              <table className="w-full text-left text-sm">
                <thead className="border-b text-xs uppercase tracking-wide text-slate-400">
                  <tr>
                    <th className="px-4 py-3">Source</th>
                    <th className="px-4 py-3">Target</th>
                    <th className="px-4 py-3">Score</th>
                    <th className="px-4 py-3">Status</th>
                    <th className="px-4 py-3 text-right">Actions</th>
                  </tr>
                </thead>
                <tbody>
                  {relationships.map((r) => (
                    <tr key={r.id} className="border-b last:border-0">
                      <td className="px-4 py-3 font-medium">{r.source}</td>
                      <td className="px-4 py-3 font-medium">{r.target}</td>
                      <td className="px-4 py-3 font-mono">{formatSigned(r.score)}</td>
                      <td className="px-4 py-3">
                        <Badge tone={r.status === 'cooperation' ? 'success' : r.status === 'hostility' ? 'danger' : 'neutral'}>{r.status}</Badge>
                      </td>
                      <td className="px-4 py-3 text-right">
                        <div className="inline-flex gap-1">
                          <Button size="sm" variant="outline" onClick={() => openRelEdit(r)} disabled={initialLocked}>
                            Edit
                          </Button>
                          <Button size="sm" variant="ghost" className="text-rose-600 dark:text-rose-400" onClick={() => setDeleteRelTarget(r)} disabled={initialLocked}>
                            Delete
                          </Button>
                        </div>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </div>
      )}

      {tab === 'rules' && (
        <Card className="space-y-4">
          {!initialLocked && (
            <div className="flex flex-wrap items-center justify-between gap-2">
              <p className="text-sm text-slate-500 dark:text-slate-400">
                Edit the universe&apos;s initial rule set. Rules are validated declaratively on the server.
              </p>
              <Button onClick={() => void saveRules()} loading={rulesSaving} disabled={!rulesDraft}>
                Save rules
              </Button>
            </div>
          )}
          {rulesDraft && (
            <RuleEditor
              rules={rulesDraft}
              onChange={setRulesDraft}
              disabled={initialLocked}
              factionIds={factionIds}
            />
          )}
        </Card>
      )}

      {tab === 'export' && (
        <Card className="space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <h2 className="text-base font-semibold">Export universe definition</h2>
              <p className="text-sm text-slate-500 dark:text-slate-400">
                Versioned JSON containing universe rules, factions, relationships, timelines, snapshots, and event histories. Credentials and session tokens are never included.
              </p>
            </div>
            <div className="flex gap-2">
              <Button variant="outline" onClick={() => void loadExport()} loading={exportLoading}>
                Refresh preview
              </Button>
              <Button variant="outline" onClick={() => exportDoc && void copyText(exportDoc)} disabled={!exportDoc}>
                Copy JSON
              </Button>
              <Button onClick={() => void downloadExport()}>Download JSON</Button>
            </div>
          </div>
          <Textarea
            label="Export document"
            value={exportDoc ?? ''}
            readOnly
            className="min-h-[360px] font-mono text-xs"
            placeholder={exportLoading ? 'Generating export…' : 'No export loaded'}
          />
        </Card>
      )}

      {/* Modals */}
      <Modal
        open={metaOpen}
        title="Edit universe details"
        onClose={() => setMetaOpen(false)}
        footer={
          <>
            <Button variant="outline" onClick={() => setMetaOpen(false)} disabled={metaSaving}>
              Cancel
            </Button>
            <Button onClick={(e) => void saveMeta(e)} loading={metaSaving}>Save changes</Button>
          </>
        }
      >
        <form onSubmit={(e) => void saveMeta(e)} className="space-y-4">
          <InlineError message={metaError} />
          <Input label="Name" value={metaName} onChange={(e) => setMetaName(e.target.value)} maxLength={120} required />
          <Textarea label="Description" value={metaDescription} onChange={(e) => setMetaDescription(e.target.value)} />
          <Input
            label="Simulation seed"
            type="number"
            value={metaSeed}
            disabled={initialLocked}
            hint={initialLocked ? 'Seed is locked after simulation starts.' : 'Changing the seed updates the tick-0 RNG state.'}
            onChange={(e) => setMetaSeed(Number(e.target.value) || 0)}
          />
        </form>
      </Modal>

      <Modal
        open={shareOpen}
        title="Read-only sharing"
        description="Anyone with an active link can view the universe, timelines, snapshots, events, and run read-only comparisons."
        onClose={() => setShareOpen(false)}
        size="lg"
      >
        <div className="space-y-4">
          <div className="flex flex-wrap items-end gap-2">
            <Input
              label="Link label (optional)"
              value={shareLabel}
              onChange={(e) => setShareLabel(e.target.value)}
              containerClassName="flex-1 min-w-[180px]"
              placeholder="For collaborators"
            />
            <Button onClick={() => void createShare()} loading={shareBusy}>
              Create link
            </Button>
          </div>
          {newSharePath && (
            <div className="rounded-lg border border-emerald-200 bg-emerald-50 p-3 text-sm dark:border-emerald-900 dark:bg-emerald-950/40">
              <p className="font-medium text-emerald-800 dark:text-emerald-200">New share link (shown once — copy it now)</p>
              <div className="mt-2 flex flex-wrap items-center gap-2">
                <code className="break-all rounded bg-white px-2 py-1 text-xs dark:bg-slate-900">{newSharePath}</code>
                <Button size="sm" variant="outline" onClick={() => void copyText(newSharePath)}>
                  Copy link
                </Button>
              </div>
            </div>
          )}
          {shares.length === 0 ? (
            <p className="text-sm text-slate-500 dark:text-slate-400">No active share links.</p>
          ) : (
            <ul className="space-y-2">
              {shares.map((s) => (
                <li key={s.id} className="flex flex-wrap items-center justify-between gap-2 rounded-lg border p-3 text-sm">
                  <div>
                    <span className="font-medium">{s.label || 'Untitled link'}</span>
                    <span className="ml-2 text-xs text-slate-400">created {formatDate(s.created_at)}</span>
                  </div>
                  <Button size="sm" variant="ghost" className="text-rose-600 dark:text-rose-400" onClick={() => void revokeShare(s.id)}>
                    Revoke
                  </Button>
                </li>
              ))}
            </ul>
          )}
        </div>
      </Modal>

      <Modal
        open={forkParent !== null}
        title="Create timeline branch"
        description={
          forkParent
            ? `Branch from "${forkParent.name}" at any committed tick between 0 and ${forkParent.current_tick}.`
            : ''
        }
        onClose={() => setForkParent(null)}
        footer={
          <>
            <Button variant="outline" onClick={() => setForkParent(null)} disabled={forkBusy}>
              Cancel
            </Button>
            <Button onClick={(e) => void submitFork(e)} loading={forkBusy}>Create branch</Button>
          </>
        }
      >
        <form onSubmit={(e) => void submitFork(e)} className="space-y-4">
          <InlineError message={forkError} />
          <Input label="Name" value={forkName} onChange={(e) => setForkName(e.target.value)} required />
          <Textarea label="Description" value={forkDescription} onChange={(e) => setForkDescription(e.target.value)} />
          <Input
            label="Fork tick"
            type="number"
            min={0}
            max={forkParent?.current_tick ?? 0}
            value={forkTick}
            onChange={(e) => setForkTick(Number(e.target.value) || 0)}
            hint="Child inherits the exact committed state and history up to this tick."
          />
        </form>
      </Modal>

      <ConfirmDialog
        open={deleteOpen}
        title="Delete universe?"
        message={`This permanently deletes "${universe.name}" and all its timelines, snapshots, events, and jobs. This cannot be undone.`}
        confirmLabel="Delete universe"
        loading={deleting}
        onConfirm={() => void confirmDelete()}
        onCancel={() => setDeleteOpen(false)}
      />

      <ConfirmDialog
        open={deleteTimelineTarget !== null}
        title="Delete timeline?"
        message={`Delete "${deleteTimelineTarget?.name ?? ''}" and all of its snapshots and event history? The parent timeline is unaffected.`}
        confirmLabel="Delete timeline"
        onConfirm={() => void confirmDeleteTimeline()}
        onCancel={() => setDeleteTimelineTarget(null)}
      />

      <Modal
        open={factionModal !== null}
        title={factionModal?.mode === 'create' ? 'Add faction' : 'Edit faction'}
        onClose={() => setFactionModal(null)}
        size="lg"
      >
        {factionModal && (
          <FactionForm
            initial={
              factionModal.mode === 'edit' && factionModal.faction
                ? {
                    stable_id: factionModal.faction.stable_id,
                    name: factionModal.faction.name,
                    description: factionModal.faction.description,
                    population: factionModal.faction.population,
                    food: factionModal.faction.food,
                    energy: factionModal.faction.energy,
                    materials: factionModal.faction.materials,
                    technology: factionModal.faction.technology,
                    stability: factionModal.faction.stability,
                    production_modifiers: factionModal.faction.production_modifiers,
                    consumption_modifiers: factionModal.faction.consumption_modifiers,
                  }
                : undefined
            }
            editing={factionModal.mode === 'edit'}
            submitLabel={factionModal.mode === 'create' ? 'Add faction' : 'Save faction'}
            onSubmit={saveFaction}
            onCancel={() => setFactionModal(null)}
          />
        )}
      </Modal>

      <ConfirmDialog
        open={deleteFactionTarget !== null}
        title="Delete faction?"
        message={`Delete "${deleteFactionTarget?.name ?? ''}"? Its relationships will also be removed.`}
        confirmLabel="Delete faction"
        onConfirm={() => void confirmDeleteFaction()}
        onCancel={() => setDeleteFactionTarget(null)}
      />

      <Modal
        open={relModal !== null}
        title={relModal?.mode === 'create' ? 'Add relationship' : 'Edit relationship'}
        onClose={() => setRelModal(null)}
        size="sm"
        footer={
          <>
            <Button variant="outline" onClick={() => setRelModal(null)}>Cancel</Button>
            <Button onClick={(e) => void submitRel(e)}>Save relationship</Button>
          </>
        }
      >
        <form onSubmit={(e) => void submitRel(e)} className="space-y-4">
          <InlineError message={relError} />
          {relModal?.mode === 'create' ? (
            <>
              <Select label="Source faction" value={relSource} onChange={(e) => setRelSource(e.target.value)}>
                {factionIds.map((fid) => (
                  <option key={fid} value={fid}>{fid}</option>
                ))}
              </Select>
              <Select label="Target faction" value={relTarget} onChange={(e) => setRelTarget(e.target.value)}>
                {factionIds.map((fid) => (
                  <option key={fid} value={fid}>{fid}</option>
                ))}
              </Select>
            </>
          ) : (
            <p className="text-sm text-slate-600 dark:text-slate-300">
              {relModal?.rel?.source} → {relModal?.rel?.target}
            </p>
          )}
          <Input
            label="Score (-100 to 100)"
            type="number"
            min={-100}
            max={100}
            value={relScore}
            onChange={(e) => setRelScore(Number(e.target.value) || 0)}
          />
        </form>
      </Modal>

      <ConfirmDialog
        open={deleteRelTarget !== null}
        title="Delete relationship?"
        message={`Remove the relationship ${deleteRelTarget?.source ?? ''} → ${deleteRelTarget?.target ?? ''}?`}
        confirmLabel="Delete relationship"
        onConfirm={() => void confirmDeleteRel()}
        onCancel={() => setDeleteRelTarget(null)}
      />
    </div>
  );
}

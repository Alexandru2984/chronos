import { useCallback, useEffect, useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import {
  ArrowLeft,
  CalendarClock,
  GitBranch,
  GitCompare,
  History,
  Save,
  Scale,
  Settings2,
  Users,
} from 'lucide-react';
import { api, ApiError } from '../api/client';
import { useAuth } from '../contexts/AuthContext';
import type {
  FactionInput,
  RelationshipInput,
  SnapshotMetadata,
  UniverseDetails,
} from '../types/chronos';
import { TimelineGraph } from '../components/TimelineGraph';
import { SingleTimelineCharts } from '../components/MetricsCharts';
import { FactionEditorPanel } from '../components/FactionEditorPanel';
import { SimulationPanel } from '../components/workspace/SimulationPanel';
import { SnapshotInspector } from '../components/workspace/SnapshotInspector';
import { RulesTabPanel } from '../components/workspace/RulesTabPanel';
import { EventsTabPanel } from '../components/workspace/EventsTabPanel';
import { CompareTabPanel } from '../components/workspace/CompareTabPanel';
import { UniverseSettingsPanel } from '../components/workspace/UniverseSettingsPanel';

type WorkspaceTab = 'timelines' | 'snapshots' | 'factions' | 'rules' | 'events' | 'compare' | 'settings';

export function UniverseWorkspacePage() {
  const { id = '' } = useParams();
  const { maxJobTicks } = useAuth();

  const [details, setDetails] = useState<UniverseDetails | null>(null);
  const [selectedTimelineId, setSelectedTimelineId] = useState('');
  const [snapshots, setSnapshots] = useState<SnapshotMetadata[]>([]);
  const [activeTab, setActiveTab] = useState<WorkspaceTab>('timelines');
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  // Editable initial entities state
  const [factionsDraft, setFactionsDraft] = useState<FactionInput[]>([]);
  const [relsDraft, setRelsDraft] = useState<RelationshipInput[]>([]);
  const [entitySaving, setEntitySaving] = useState(false);
  const [entityMsg, setEntityMsg] = useState('');

  const loadUniverse = useCallback(async () => {
    if (!id) return;
    setError('');
    try {
      const res = await api.getUniverse(id);
      setDetails(res);
      setFactionsDraft(res.factions || []);
      setRelsDraft(res.relationships || []);
      setSelectedTimelineId((prev) => {
        if (prev && res.timelines.some((t) => t.id === prev)) return prev;
        const root = res.timelines.find((t) => t.is_root) || res.timelines[0];
        return root ? root.id : '';
      });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Unable to load universe');
    } finally {
      setLoading(false);
    }
  }, [id]);

  useEffect(() => {
    setLoading(true);
    void loadUniverse();
  }, [loadUniverse]);

  const loadSnapshots = useCallback(async () => {
    if (!selectedTimelineId) return;
    try {
      const res = await api.listSnapshots(selectedTimelineId);
      setSnapshots(res.snapshots || []);
    } catch {
      setSnapshots([]);
    }
  }, [selectedTimelineId]);

  useEffect(() => {
    void loadSnapshots();
  }, [loadSnapshots]);

  const handleTimelineMutated = useCallback(async () => {
    await loadUniverse();
    await loadSnapshots();
  }, [loadUniverse, loadSnapshots]);

  const handleSaveEntities = async () => {
    if (!details) return;
    setEntitySaving(true);
    setEntityMsg('');
    setError('');
    try {
      const res = await api.replaceEntities(details.universe.id, factionsDraft, relsDraft);
      setDetails(res);
      setEntityMsg('Initial factions and relationships saved.');
      await loadSnapshots();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to save factions');
    } finally {
      setEntitySaving(false);
    }
  };

  if (loading) {
    return <div className="p-12 text-center text-sm text-slate-500">Loading universe workspace…</div>;
  }

  if (!details) {
    return (
      <div className="max-w-lg mx-auto mt-10 rounded-xl border border-rose-500/30 bg-rose-500/10 p-6 text-center space-y-3">
        <p className="text-sm text-rose-700 dark:text-rose-300">{error || 'Universe not found.'}</p>
        <Link to="/" className="inline-flex items-center gap-1.5 text-sm font-semibold text-cosmos-500 hover:underline">
          <ArrowLeft className="w-4 h-4" />
          Back to Dashboard
        </Link>
      </div>
    );
  }

  const readOnly = details.universe.access_role === 'read';
  const activeTimeline =
    details.timelines.find((t) => t.id === selectedTimelineId) || details.timelines[0] || null;
  const factionKeys = details.factions.map((f) => f.key);

  const tabs: Array<{ id: WorkspaceTab; label: string; icon: typeof GitBranch }> = [
    { id: 'timelines', label: 'Timelines & Simulation', icon: GitBranch },
    { id: 'snapshots', label: 'Snapshot Inspector', icon: History },
    { id: 'factions', label: 'Factions & Diplomacy', icon: Users },
    { id: 'rules', label: 'Rules', icon: Scale },
    { id: 'events', label: 'Events', icon: CalendarClock },
    { id: 'compare', label: 'Compare', icon: GitCompare },
    { id: 'settings', label: 'Settings & Share', icon: Settings2 },
  ];

  const handleQuickForkFromInspector = async (tick: number) => {
    if (!activeTimeline) return;
    const branchName = `${activeTimeline.name} (t=${tick})`;
    try {
      const res = await api.forkTimeline(activeTimeline.id, {
        fork_tick: tick,
        name: branchName,
        description: `Branched from ${activeTimeline.name} at tick ${tick}`,
      });
      await loadUniverse();
      setSelectedTimelineId(res.timeline.id);
      setActiveTab('timelines');
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to fork timeline');
    }
  };

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <Link
            to="/"
            className="inline-flex items-center gap-1 text-xs font-medium text-slate-500 hover:text-cosmos-500 mb-1"
          >
            <ArrowLeft className="w-3.5 h-3.5" />
            All Universes
          </Link>
          <div className="flex flex-wrap items-center gap-2.5">
            <h1 className="text-2xl font-bold tracking-tight text-slate-900 dark:text-white">
              {details.universe.name}
            </h1>
            {readOnly && (
              <span className="px-2.5 py-0.5 rounded-full text-xs font-semibold bg-sky-500/15 text-sky-600 dark:text-sky-300">
                Read-only Access
              </span>
            )}
            <span className="text-xs font-mono text-slate-500">Seed {details.universe.seed}</span>
          </div>
          {details.universe.description && (
            <p className="mt-1 text-sm text-slate-600 dark:text-slate-400">{details.universe.description}</p>
          )}
        </div>
      </div>

      {error && (
        <div role="alert" className="rounded-lg border border-rose-500/30 bg-rose-500/10 px-4 py-3 text-sm text-rose-700 dark:text-rose-300">
          {error}
        </div>
      )}

      {/* Tab Navigation */}
      <div className="border-b border-slate-200 dark:border-slate-800 overflow-x-auto">
        <nav className="flex items-center gap-1 min-w-max" aria-label="Workspace sections">
          {tabs.map((tab) => {
            const Icon = tab.icon;
            const active = activeTab === tab.id;
            return (
              <button
                key={tab.id}
                type="button"
                onClick={() => setActiveTab(tab.id)}
                className={`inline-flex items-center gap-2 px-4 py-2.5 text-sm font-medium border-b-2 transition ${
                  active
                    ? 'border-cosmos-500 text-cosmos-600 dark:text-cosmos-300'
                    : 'border-transparent text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-white'
                }`}
              >
                <Icon className="w-4 h-4" />
                {tab.label}
              </button>
            );
          })}
        </nav>
      </div>

      {activeTab === 'timelines' && activeTimeline && (
        <div className="space-y-5">
          <TimelineGraph
            timelines={details.timelines}
            selectedId={activeTimeline.id}
            onSelect={setSelectedTimelineId}
          />
          <SimulationPanel
            timeline={activeTimeline}
            readOnly={readOnly}
            maxJobTicks={maxJobTicks}
            onTimelineMutated={handleTimelineMutated}
            onSelectTimeline={setSelectedTimelineId}
          />
          <SingleTimelineCharts snapshots={snapshots} />
        </div>
      )}

      {activeTab === 'snapshots' && activeTimeline && (
        <SnapshotInspector
          timeline={activeTimeline}
          snapshots={snapshots}
          readOnly={readOnly}
          onForkAtTick={handleQuickForkFromInspector}
        />
      )}

      {activeTab === 'factions' && (
        <div className="space-y-4">
          {entityMsg && (
            <div className="rounded-lg border border-emerald-500/30 bg-emerald-500/10 px-4 py-3 text-sm text-emerald-700 dark:text-emerald-300">
              {entityMsg}
            </div>
          )}
          <FactionEditorPanel
            factions={factionsDraft}
            relationships={relsDraft}
            onChangeFactions={setFactionsDraft}
            onChangeRelationships={setRelsDraft}
            readOnly={readOnly}
          />
          {!readOnly && (
            <div className="flex justify-end">
              <button
                type="button"
                disabled={entitySaving}
                onClick={handleSaveEntities}
                className="inline-flex items-center gap-2 px-5 py-2.5 rounded-lg text-sm font-semibold bg-cosmos-600 hover:bg-cosmos-700 text-white disabled:opacity-50"
              >
                <Save className="w-4 h-4" />
                {entitySaving ? 'Saving…' : 'Save Factions & Diplomacy'}
              </button>
            </div>
          )}
        </div>
      )}

      {activeTab === 'rules' && activeTimeline && (
        <RulesTabPanel
          timeline={activeTimeline}
          factionKeys={factionKeys}
          readOnly={readOnly}
          onUpdated={loadUniverse}
        />
      )}

      {activeTab === 'events' && activeTimeline && (
        <EventsTabPanel timeline={activeTimeline} factionKeys={factionKeys} readOnly={readOnly} />
      )}

      {activeTab === 'compare' && <CompareTabPanel timelines={details.timelines} />}

      {activeTab === 'settings' && (
        <UniverseSettingsPanel universe={details.universe} readOnly={readOnly} onUpdated={loadUniverse} />
      )}
    </div>
  );
}

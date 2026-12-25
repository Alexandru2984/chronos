import React, { useCallback, useEffect, useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import {
  ArrowLeft,
  CalendarClock,
  Download,
  Edit3,
  GitBranch,
  GitCompare,
  Layers,
  Plus,
  Scale,
  Settings,
  Share2,
  Trash2,
  Users,
} from 'lucide-react';
import { api } from '../api/client';
import { ComparisonWorkspacePanel } from '../components/ComparisonWorkspacePanel';
import { ConfirmDialog } from '../components/ConfirmDialog';
import { EventEditorPanel } from '../components/EventEditorPanel';
import { FactionEditorPanel } from '../components/FactionEditorPanel';
import { ForkTimelineModal } from '../components/ForkTimelineModal';
import { RuleEditorPanel } from '../components/RuleEditorPanel';
import { SimulationAndInspectorPanel } from '../components/SimulationAndInspectorPanel';
import { TimelineGraphPanel } from '../components/TimelineGraphPanel';
import type {
  EventExecutionRecord,
  FactionState,
  RelationshipState,
  RuleSet,
  SnapshotSummary,
  Timeline,
  TimelineEvent,
  Universe,
  UniverseShare,
} from '../types/models';

type WorkspaceTab = 'simulator' | 'factions' | 'rules' | 'events' | 'compare' | 'settings';

export function UniverseWorkspacePage() {
  const { id: universeId = '' } = useParams<{ id: string }>();
  const navigate = useNavigate();

  const [universe, setUniverse] = useState<Universe | null>(null);
  const [timelines, setTimelines] = useState<Timeline[]>([]);
  const [selectedTimelineId, setSelectedTimelineId] = useState<string>('');
  const [snapshots, setSnapshots] = useState<SnapshotSummary[]>([]);
  const [events, setEvents] = useState<TimelineEvent[]>([]);
  const [executions, setExecutions] = useState<EventExecutionRecord[]>([]);
  const [shares, setShares] = useState<UniverseShare[]>([]);

  const [activeTab, setActiveTab] = useState<WorkspaceTab>('simulator');
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  // Editable copies for Factions, Timeline Rules, and Metadata
  const [draftFactions, setDraftFactions] = useState<FactionState[]>([]);
  const [draftRelationships, setDraftRelationships] = useState<RelationshipState[]>([]);
  const [draftRules, setDraftRules] = useState<RuleSet | null>(null);
  const [draftMetaName, setDraftMetaName] = useState('');
  const [draftMetaDesc, setDraftMetaDesc] = useState('');
  const [draftSeed, setDraftSeed] = useState(0);
  const [savingConfig, setSavingConfig] = useState(false);

  // Modals
  const [forkOpen, setForkOpen] = useState(false);
  const [forkDefaultTick, setForkDefaultTick] = useState<number | undefined>(undefined);
  const [renameTimelineOpen, setRenameTimelineOpen] = useState(false);
  const [renameValue, setRenameValue] = useState('');
  const [deleteTimelineConfirm, setDeleteTimelineConfirm] = useState(false);
  const [deleteUniverseConfirm, setDeleteUniverseConfirm] = useState(false);
  const [shareIdentifier, setShareIdentifier] = useState('');

  const selectedTimeline = timelines.find((t) => t.id === selectedTimelineId) ?? timelines[0] ?? null;
  const readOnly = universe?.access_role === 'viewer';

  const loadTimelineArtifacts = useCallback(async (tlId: string) => {
    if (!tlId) return;
    const [snaps, evData] = await Promise.all([api.listSnapshots(tlId), api.listEvents(tlId)]);
    setSnapshots(snaps);
    setEvents(evData.events);
    setExecutions(evData.executions);
  }, []);

  const loadAll = useCallback(
    async (preferredTimelineId?: string) => {
      if (!universeId) return;
      setError('');
      try {
        const [u, tls] = await Promise.all([
          api.getUniverse(universeId),
          api.listTimelines(universeId),
        ]);
        setUniverse(u);
        setDraftFactions(structuredClone(u.initial_config.factions));
        setDraftRelationships(structuredClone(u.initial_config.relationships));
        setDraftMetaName(u.name);
        setDraftMetaDesc(u.description);
        setDraftSeed(u.seed);
        setTimelines(tls);

        const targetTl =
          tls.find((t) => t.id === (preferredTimelineId || selectedTimelineId)) ?? tls[0] ?? null;
        if (targetTl) {
          setSelectedTimelineId(targetTl.id);
          setDraftRules(structuredClone(targetTl.rules));
          await loadTimelineArtifacts(targetTl.id);
        }

        if (u.access_role !== 'viewer') {
          const sh = await api.listShares(u.id);
          setShares(sh);
        }
      } catch (err) {
        setError(err instanceof Error ? err.message : 'Failed to load universe workspace');
      } finally {
        setLoading(false);
      }
    },
    [universeId, selectedTimelineId, loadTimelineArtifacts]
  );

  useEffect(() => {
    void loadAll();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [universeId]);

  const handleSelectTimeline = async (tlId: string) => {
    setSelectedTimelineId(tlId);
    const found = timelines.find((t) => t.id === tlId);
    if (found) {
      setDraftRules(structuredClone(found.rules));
    }
    await loadTimelineArtifacts(tlId);
  };

  const showToast = (msg: string) => {
    setNotice(msg);
    setTimeout(() => setNotice(''), 3500);
  };

  const handleSaveFactions = async () => {
    if (!universe) return;
    setSavingConfig(true);
    setError('');
    try {
      const updated = await api.updateUniverse(universe.id, {
        initial_config: {
          factions: draftFactions,
          relationships: draftRelationships,
          rules: universe.initial_config.rules,
        },
      });
      setUniverse(updated);
      await loadAll(selectedTimeline?.id);
      showToast('Saved civilizations and initial resource configuration.');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to save entity configuration');
    } finally {
      setSavingConfig(false);
    }
  };

  const handleSaveTimelineRules = async () => {
    if (!selectedTimeline || !draftRules) return;
    setSavingConfig(true);
    setError('');
    try {
      await api.updateTimeline(selectedTimeline.id, { rules: draftRules });
      await loadAll(selectedTimeline.id);
      showToast(`Saved simulation laws for "${selectedTimeline.name}".`);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to save timeline rules');
    } finally {
      setSavingConfig(false);
    }
  };

  const handleCreateRootTimeline = async () => {
    if (!universe) return;
    try {
      const created = await api.createRootTimeline(universe.id, {
        name: `Root Timeline ${timelines.length + 1}`,
        description: 'Independent root timeline initialized from universe config at tick 0',
      });
      await loadAll(created.id);
      showToast(`Created root timeline "${created.name}".`);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to create root timeline');
    }
  };

  const handleRenameTimeline = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!selectedTimeline || !renameValue.trim()) return;
    try {
      await api.updateTimeline(selectedTimeline.id, { name: renameValue.trim() });
      setRenameTimelineOpen(false);
      await loadAll(selectedTimeline.id);
      showToast('Timeline renamed.');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to rename timeline');
    }
  };

  const handleToggleArchiveTimeline = async () => {
    if (!selectedTimeline) return;
    const nextStatus = selectedTimeline.status === 'active' ? 'archived' : 'active';
    try {
      await api.updateTimeline(selectedTimeline.id, { status: nextStatus });
      await loadAll(selectedTimeline.id);
      showToast(`Timeline ${nextStatus}.`);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to update timeline status');
    }
  };

  const handleDeleteTimeline = async () => {
    if (!selectedTimeline) return;
    try {
      await api.deleteTimeline(selectedTimeline.id);
      setDeleteTimelineConfirm(false);
      const remaining = timelines.find((t) => t.id !== selectedTimeline.id);
      await loadAll(remaining?.id);
      showToast('Timeline deleted.');
    } catch (err) {
      setDeleteTimelineConfirm(false);
      setError(err instanceof Error ? err.message : 'Cannot delete timeline');
    }
  };

  const handleExportUniverse = async () => {
    if (!universe) return;
    try {
      const doc = await api.exportUniverse(universe.id);
      const blob = new Blob([JSON.stringify(doc, null, 2)], { type: 'application/json' });
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = `chronos-${universe.name.toLowerCase().replace(/[^a-z0-9]+/g, '-')}.json`;
      a.click();
      URL.revokeObjectURL(url);
      showToast('Exported complete versioned JSON universe archive.');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to export universe');
    }
  };

  const handleSaveUniverseSettings = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!universe) return;
    setSavingConfig(true);
    try {
      await api.updateUniverse(universe.id, {
        name: draftMetaName.trim(),
        description: draftMetaDesc,
        seed: Math.trunc(draftSeed),
      });
      await loadAll(selectedTimeline?.id);
      showToast('Updated universe metadata and seed.');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to update universe settings');
    } finally {
      setSavingConfig(false);
    }
  };

  const handleAddShare = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!universe || !shareIdentifier.trim()) return;
    try {
      await api.addShare(universe.id, shareIdentifier.trim());
      setShareIdentifier('');
      const updatedShares = await api.listShares(universe.id);
      setShares(updatedShares);
      showToast('Granted read-only sharing permission.');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to add share');
    }
  };

  if (loading) {
    return <div className="py-16 text-center text-sm text-slate-500">Loading universe observatory...</div>;
  }

  if (!universe) {
    return (
      <div className="py-16 text-center space-y-3">
        <p className="text-rose-600 dark:text-rose-400 font-medium">{error || 'Universe not found.'}</p>
        <Link to="/" className="text-sm text-sky-600 hover:underline">
          &larr; Return to Universes Dashboard
        </Link>
      </div>
    );
  }

  return (
    <div className="space-y-5">
      {/* Header Bar */}
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <div className="flex items-center gap-2 text-xs text-slate-500 mb-1">
            <Link to="/" className="hover:text-sky-500 inline-flex items-center gap-1">
              <ArrowLeft className="w-3.5 h-3.5" />
              Universes
            </Link>
            <span>/</span>
            <span className="font-mono">Seed #{universe.seed}</span>
            {readOnly && (
              <span className="px-2 py-0.5 rounded-full bg-indigo-100 text-indigo-800 dark:bg-indigo-950 dark:text-indigo-300 font-semibold">
                Read-Only Viewer
              </span>
            )}
          </div>
          <h1 className="text-2xl font-bold">{universe.name}</h1>
          {universe.description && (
            <p className="text-xs text-slate-500 dark:text-slate-400 mt-0.5 max-w-2xl">{universe.description}</p>
          )}
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <button
            type="button"
            onClick={() => void handleExportUniverse()}
            data-testid="export-universe-btn"
            className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium border border-slate-300 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800"
          >
            <Download className="w-3.5 h-3.5" />
            Export JSON
          </button>
          {!readOnly && selectedTimeline && (
            <button
              type="button"
              onClick={() => {
                setForkDefaultTick(selectedTimeline.current_tick);
                setForkOpen(true);
              }}
              data-testid="open-fork-modal-btn"
              className="inline-flex items-center gap-1.5 px-3.5 py-1.5 rounded-lg text-xs font-semibold bg-sky-600 hover:bg-sky-500 text-white shadow-sm"
            >
              <GitBranch className="w-3.5 h-3.5" />
              Branch Timeline
            </button>
          )}
        </div>
      </div>

      {error && (
        <div className="p-3 rounded-lg text-xs bg-rose-50 text-rose-700 dark:bg-rose-950/60 dark:text-rose-300 border border-rose-200 dark:border-rose-800">
          {error}
        </div>
      )}
      {notice && (
        <div className="p-3 rounded-lg text-xs bg-emerald-50 text-emerald-800 dark:bg-emerald-950/60 dark:text-emerald-300 border border-emerald-200 dark:border-emerald-800">
          {notice}
        </div>
      )}

      {/* Active Timeline Selector Strip */}
      {selectedTimeline && (
        <div className="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-3.5 flex flex-wrap items-center justify-between gap-3">
          <div className="flex flex-wrap items-center gap-2">
            <span className="text-xs font-semibold text-slate-500">Active Timeline:</span>
            <select
              aria-label="Active timeline selector"
              data-testid="active-timeline-select"
              value={selectedTimeline.id}
              onChange={(e) => void handleSelectTimeline(e.target.value)}
              className="px-3 py-1.5 rounded-lg text-sm font-semibold border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-800"
            >
              {timelines.map((tl) => (
                <option key={tl.id} value={tl.id}>
                  {tl.name} (Fork #{tl.fork_tick} &rarr; Tick #{tl.current_tick})
                  {tl.status === 'archived' ? ' [Archived]' : ''}
                </option>
              ))}
            </select>

            {!readOnly && (
              <>
                <button
                  type="button"
                  onClick={() => {
                    setRenameValue(selectedTimeline.name);
                    setRenameTimelineOpen(true);
                  }}
                  className="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg text-xs border border-slate-200 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800"
                >
                  <Edit3 className="w-3.5 h-3.5" />
                  Rename
                </button>
                <button
                  type="button"
                  onClick={() => void handleToggleArchiveTimeline()}
                  className="px-2.5 py-1.5 rounded-lg text-xs border border-slate-200 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800"
                >
                  {selectedTimeline.status === 'active' ? 'Archive' : 'Restore'}
                </button>
                {timelines.length > 1 && (
                  <button
                    type="button"
                    onClick={() => setDeleteTimelineConfirm(true)}
                    className="p-1.5 rounded-lg text-rose-500 hover:bg-rose-50 dark:hover:bg-rose-950/40"
                    aria-label="Delete selected timeline"
                  >
                    <Trash2 className="w-4 h-4" />
                  </button>
                )}
              </>
            )}
          </div>

          {!readOnly && (
            <button
              type="button"
              onClick={() => void handleCreateRootTimeline()}
              className="inline-flex items-center gap-1 text-xs font-semibold text-sky-600 dark:text-sky-400 hover:underline"
            >
              <Plus className="w-3.5 h-3.5" />
              New Root Timeline
            </button>
          )}
        </div>
      )}

      {/* Workspace Navigation Tabs */}
      <div className="border-b border-slate-200 dark:border-slate-800 flex flex-wrap gap-1">
        {(
          [
            ['simulator', 'Timeline Graph & Simulator', Layers],
            ['factions', 'Factions & Diplomacy', Users],
            ['rules', 'Rules Engine', Scale],
            ['events', 'Events Engine', CalendarClock],
            ['compare', `Compare (${timelines.length})`, GitCompare],
            ['settings', 'Settings & Sharing', Settings],
          ] as const
        ).map(([key, label, Icon]) => (
          <button
            key={key}
            type="button"
            data-testid={`tab-${key}`}
            onClick={() => setActiveTab(key)}
            className={`inline-flex items-center gap-1.5 px-3.5 py-2.5 text-xs font-semibold border-b-2 transition-colors ${
              activeTab === key
                ? 'border-sky-500 text-sky-600 dark:text-sky-400'
                : 'border-transparent text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-white'
            }`}
          >
            <Icon className="w-3.5 h-3.5" />
            {label}
          </button>
        ))}
      </div>

      {/* Tab Content */}
      {activeTab === 'simulator' && selectedTimeline && (
        <div className="space-y-6">
          <TimelineGraphPanel
            timelines={timelines}
            selectedTimelineId={selectedTimeline.id}
            onSelectTimeline={(tlId) => void handleSelectTimeline(tlId)}
          />
          <SimulationAndInspectorPanel
            timeline={selectedTimeline}
            snapshots={snapshots}
            readOnly={readOnly}
            onRefreshTimelineData={() => loadAll(selectedTimeline.id)}
            onOpenForkAtTick={(tick) => {
              setForkDefaultTick(tick);
              setForkOpen(true);
            }}
          />
        </div>
      )}

      {activeTab === 'factions' && (
        <FactionEditorPanel
          factions={draftFactions}
          relationships={draftRelationships}
          readOnly={readOnly}
          saving={savingConfig}
          onChange={(nextF, nextR) => {
            setDraftFactions(nextF);
            setDraftRelationships(nextR);
          }}
          onSave={handleSaveFactions}
        />
      )}

      {activeTab === 'rules' && draftRules && (
        <RuleEditorPanel
          rules={draftRules}
          factions={draftFactions}
          readOnly={readOnly}
          scopeLabel={`Timeline Rules — ${selectedTimeline?.name ?? ''}`}
          saving={savingConfig}
          onChange={setDraftRules}
          onSave={handleSaveTimelineRules}
        />
      )}

      {activeTab === 'events' && selectedTimeline && (
        <EventEditorPanel
          currentTick={selectedTimeline.current_tick}
          factions={draftFactions}
          events={events}
          executions={executions}
          readOnly={readOnly}
          onCreateEvent={async (ev) => {
            await api.createEvent(selectedTimeline.id, ev);
            await loadTimelineArtifacts(selectedTimeline.id);
            showToast(`Added event "${ev.name}".`);
          }}
          onDeleteEvent={async (evId) => {
            await api.deleteEvent(selectedTimeline.id, evId);
            await loadTimelineArtifacts(selectedTimeline.id);
            showToast('Deleted pending event.');
          }}
        />
      )}

      {activeTab === 'compare' && <ComparisonWorkspacePanel timelines={timelines} />}

      {activeTab === 'settings' && (
        <div className="space-y-6">
          <form
            onSubmit={(e) => void handleSaveUniverseSettings(e)}
            className="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 shadow-sm space-y-4"
          >
            <h3 className="text-base font-semibold">Universe Metadata &amp; Simulation Seed</h3>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
              <div>
                <label className="block text-xs font-semibold mb-1">Universe Name</label>
                <input
                  type="text"
                  disabled={readOnly}
                  value={draftMetaName}
                  onChange={(e) => setDraftMetaName(e.target.value)}
                  className="w-full px-3 py-2 rounded-lg text-sm border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800"
                />
              </div>
              <div>
                <label className="block text-xs font-semibold mb-1">Deterministic Simulation Seed</label>
                <input
                  type="number"
                  disabled={readOnly}
                  value={draftSeed}
                  onChange={(e) => setDraftSeed(Number(e.target.value) || 0)}
                  className="w-full px-3 py-2 rounded-lg text-sm font-mono border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800"
                />
              </div>
            </div>
            <div>
              <label className="block text-xs font-semibold mb-1">Description</label>
              <textarea
                rows={3}
                disabled={readOnly}
                value={draftMetaDesc}
                onChange={(e) => setDraftMetaDesc(e.target.value)}
                className="w-full px-3 py-2 rounded-lg text-sm border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800"
              />
            </div>
            {!readOnly && (
              <div className="flex justify-end">
                <button
                  type="submit"
                  disabled={savingConfig}
                  className="px-4 py-2 rounded-lg text-sm font-semibold bg-sky-600 hover:bg-sky-500 text-white"
                >
                  Save Universe Metadata
                </button>
              </div>
            )}
          </form>

          {!readOnly && (
            <div className="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 shadow-sm space-y-4">
              <div className="flex items-center justify-between">
                <div>
                  <h3 className="text-base font-semibold flex items-center gap-2">
                    <Share2 className="w-4 h-4 text-indigo-500" />
                    Read-Only Account Sharing
                  </h3>
                  <p className="text-xs text-slate-500 dark:text-slate-400">
                    Grant read-only inspection, comparison, and export access to specific Chronos users.
                  </p>
                </div>
                <label className="flex items-center gap-2 text-xs font-medium">
                  <input
                    type="checkbox"
                    checked={universe.is_shared_public}
                    onChange={async (e) => {
                      const updated = await api.updateUniverse(universe.id, {
                        is_shared_public: e.target.checked,
                      });
                      setUniverse(updated);
                      showToast('Updated read-only visibility.');
                    }}
                  />
                  Share Read-Only With All Peers
                </label>
              </div>

              <form onSubmit={(e) => void handleAddShare(e)} className="flex gap-2">
                <input
                  type="text"
                  placeholder="Enter peer username or email..."
                  aria-label="Share recipient username or email"
                  value={shareIdentifier}
                  onChange={(e) => setShareIdentifier(e.target.value)}
                  className="flex-1 px-3 py-2 rounded-lg text-sm border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800"
                />
                <button
                  type="submit"
                  className="px-4 py-2 rounded-lg text-sm font-semibold bg-indigo-600 hover:bg-indigo-500 text-white"
                >
                  Grant Read-Only
                </button>
              </form>

              {shares.length > 0 && (
                <div className="divide-y divide-slate-200 dark:divide-slate-800">
                  {shares.map((sh) => (
                    <div key={sh.id} className="py-2 flex items-center justify-between text-sm">
                      <div>
                        <span className="font-semibold">@{sh.shared_with_username}</span>{' '}
                        <span className="text-xs text-slate-500">({sh.shared_with_email})</span>
                      </div>
                      <button
                        type="button"
                        onClick={async () => {
                          await api.removeShare(universe.id, sh.id);
                          setShares(shares.filter((x) => x.id !== sh.id));
                        }}
                        className="text-xs text-rose-500 hover:underline"
                      >
                        Revoke
                      </button>
                    </div>
                  ))}
                </div>
              )}
            </div>
          )}

          {!readOnly && (
            <div className="rounded-xl border border-rose-200 dark:border-rose-900/60 bg-rose-50/40 dark:bg-rose-950/20 p-5 flex flex-wrap items-center justify-between gap-3">
              <div>
                <h3 className="text-sm font-bold text-rose-700 dark:text-rose-400">Danger Zone</h3>
                <p className="text-xs text-slate-600 dark:text-slate-400">
                  Permanently delete this universe and all branched timelines.
                </p>
              </div>
              <button
                type="button"
                onClick={() => setDeleteUniverseConfirm(true)}
                className="px-4 py-2 rounded-lg text-xs font-semibold bg-rose-600 hover:bg-rose-500 text-white"
              >
                Delete Universe
              </button>
            </div>
          )}
        </div>
      )}

      {/* Rename Timeline Modal */}
      {renameTimelineOpen && selectedTimeline && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center p-4 bg-slate-950/70 backdrop-blur-sm"
          role="dialog"
          aria-modal="true"
        >
          <form
            onSubmit={(e) => void handleRenameTimeline(e)}
            className="w-full max-w-sm rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 space-y-4 shadow-xl"
          >
            <h3 className="text-base font-bold">Rename Timeline</h3>
            <input
              type="text"
              required
              value={renameValue}
              onChange={(e) => setRenameValue(e.target.value)}
              className="w-full px-3 py-2 rounded-lg text-sm border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800"
            />
            <div className="flex justify-end gap-2">
              <button
                type="button"
                onClick={() => setRenameTimelineOpen(false)}
                className="px-3 py-1.5 rounded-lg text-xs border border-slate-300 dark:border-slate-700"
              >
                Cancel
              </button>
              <button
                type="submit"
                className="px-3 py-1.5 rounded-lg text-xs font-semibold bg-sky-600 text-white"
              >
                Save Name
              </button>
            </div>
          </form>
        </div>
      )}

      <ForkTimelineModal
        open={forkOpen}
        parentTimeline={selectedTimeline}
        defaultForkTick={forkDefaultTick}
        onClose={() => setForkOpen(false)}
        onSubmit={async (input) => {
          if (!selectedTimeline) return;
          const child = await api.forkTimeline(selectedTimeline.id, input);
          await loadAll(child.id);
          showToast(`Branched timeline "${child.name}" from Tick #${child.fork_tick}.`);
        }}
      />

      <ConfirmDialog
        open={deleteTimelineConfirm}
        title="Delete Timeline?"
        description={`Delete "${selectedTimeline?.name ?? ''}" and its snapshots? Timelines with dependent child branches cannot be deleted until child branches are removed.`}
        confirmLabel="Delete Timeline"
        onCancel={() => setDeleteTimelineConfirm(false)}
        onConfirm={() => void handleDeleteTimeline()}
      />

      <ConfirmDialog
        open={deleteUniverseConfirm}
        title="Delete Universe Permanently?"
        description={`Permanently delete "${universe.name}" and all timelines?`}
        confirmLabel="Delete Universe"
        onCancel={() => setDeleteUniverseConfirm(false)}
        onConfirm={async () => {
          await api.deleteUniverse(universe.id);
          navigate('/');
        }}
      />
    </div>
  );
}

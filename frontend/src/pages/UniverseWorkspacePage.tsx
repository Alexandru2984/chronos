import React, { useCallback, useEffect, useRef, useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import {
  Archive,
  CheckCircle2,
  Download,
  GitBranch,
  GitCompare,
  Play,
  RotateCcw,
  Share2,
  ShieldCheck,
  Square,
  Trash2,
} from 'lucide-react';
import {
  CartesianGrid,
  Legend,
  Line,
  LineChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts';
import { api, APIClientError } from '../api/client';
import type {
  ConditionalEvent,
  EventEffects,
  ReplayVerification,
  ScheduledEvent,
  SimulationJob,
  Snapshot,
  Timeline,
  TimelineDetail,
  Universe,
  UniverseShare,
} from '../types/chronos';
import { TimelineGraph } from '../components/TimelineGraph';
import { EventsTab, FactionsTab, RulesTab, SnapshotsTab } from '../components/TimelineTabs';
import { Badge, Button, Card, ConfirmDialog, ErrorBanner, InputField, LoadingState } from '../components/ui';

type WorkspaceTab = 'charts' | 'factions' | 'rules' | 'events' | 'snapshots';

export function UniverseWorkspacePage() {
  const { id: universeId } = useParams<{ id: string }>();
  const [universe, setUniverse] = useState<Universe | null>(null);
  const [timelines, setTimelines] = useState<Timeline[]>([]);
  const [selectedTimelineId, setSelectedTimelineId] = useState<string>('');
  const [detail, setDetail] = useState<TimelineDetail | null>(null);
  const [snapshots, setSnapshots] = useState<Snapshot[]>([]);
  const [scheduledEvents, setScheduledEvents] = useState<ScheduledEvent[]>([]);
  const [conditionalEvents, setConditionalEvents] = useState<ConditionalEvent[]>([]);
  const [executions, setExecutions] = useState<
    Array<{
      id: string;
      event_kind: 'scheduled' | 'conditional';
      event_stable_key: string;
      event_name: string;
      execution_tick: number;
      applied_effects: EventEffects;
    }>
  >([]);
  const [activeTab, setActiveTab] = useState<WorkspaceTab>('charts');
  const [inspectTick, setInspectTick] = useState<number>(0);

  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  // Simulation controls
  const [simTicks, setSimTicks] = useState(10);
  const [activeJob, setActiveJob] = useState<SimulationJob | null>(null);
  const [replayResult, setReplayResult] = useState<ReplayVerification | null>(null);
  const sseRef = useRef<EventSource | null>(null);

  // Modals
  const [showForkModal, setShowForkModal] = useState(false);
  const [forkName, setForkName] = useState('');
  const [forkDesc, setForkDesc] = useState('');
  const [forkTick, setForkTick] = useState(0);

  const [showEditUniverse, setShowEditUniverse] = useState(false);
  const [editUnivName, setEditUnivName] = useState('');
  const [editUnivDesc, setEditUnivDesc] = useState('');
  const [editUnivSeed, setEditUnivSeed] = useState(1);

  const [showShareModal, setShowShareModal] = useState(false);
  const [shares, setShares] = useState<UniverseShare[]>([]);
  const [shareUser, setShareUser] = useState('');

  const [renameTlName, setRenameTlName] = useState('');
  const [showRenameTl, setShowRenameTl] = useState(false);
  const [confirmDeleteTl, setConfirmDeleteTl] = useState(false);

  const loadUniverse = useCallback(async () => {
    if (!universeId) return;
    const res = await api.getUniverse(universeId);
    setUniverse(res.universe);
    setTimelines(res.timelines || []);
    setEditUnivName(res.universe.name);
    setEditUnivDesc(res.universe.description);
    setEditUnivSeed(res.universe.seed);

    setSelectedTimelineId((prev) => {
      if (prev && res.timelines.some((t) => t.id === prev)) return prev;
      const root = res.timelines.find((t) => t.is_root) || res.timelines[0];
      return root?.id || '';
    });
  }, [universeId]);

  const loadTimelineData = useCallback(async (tlId: string) => {
    if (!tlId) return;
    const [d, snaps, evs, jobsRes] = await Promise.all([
      api.getTimeline(tlId),
      api.listSnapshots(tlId),
      api.listEvents(tlId),
      api.listTimelineJobs(tlId),
    ]);
    setDetail(d);
    setSnapshots(snaps.snapshots || []);
    setScheduledEvents(evs.scheduled_events || []);
    setConditionalEvents(evs.conditional_events || []);
    setExecutions(evs.executions || []);
    setForkTick(d.timeline.current_tick);
    setInspectTick(d.timeline.current_tick);
    setRenameTlName(d.timeline.name);

    const running = (jobsRes.jobs || []).find((j) => j.status === 'queued' || j.status === 'running');
    if (running) {
      setActiveJob(running);
    }
  }, []);

  useEffect(() => {
    setLoading(true);
    setError('');
    loadUniverse()
      .catch((err) => setError(err instanceof APIClientError ? err.message : 'Failed to load universe'))
      .finally(() => setLoading(false));
  }, [loadUniverse]);

  useEffect(() => {
    if (!selectedTimelineId) return;
    setReplayResult(null);
    loadTimelineData(selectedTimelineId).catch((err) =>
      setError(err instanceof APIClientError ? err.message : 'Failed to load timeline'),
    );
  }, [selectedTimelineId, loadTimelineData]);

  // SSE subscription for active simulation jobs
  useEffect(() => {
    if (!activeJob || (activeJob.status !== 'queued' && activeJob.status !== 'running')) {
      return;
    }
    if (sseRef.current) {
      sseRef.current.close();
    }
    const es = new EventSource(`/api/v1/jobs/${activeJob.id}/stream`, { withCredentials: true });
    sseRef.current = es;

    const handleEvent = (e: MessageEvent) => {
      try {
        const data = JSON.parse(e.data);
        setActiveJob((prev) =>
          prev
            ? {
                ...prev,
                status: data.status,
                completed_ticks: data.completed_ticks,
                error_message: data.error_message,
              }
            : null,
        );
        if (data.status === 'completed' || data.status === 'cancelled' || data.status === 'failed') {
          es.close();
          sseRef.current = null;
          void loadUniverse();
          void loadTimelineData(activeJob.timeline_id);
        }
      } catch {
        // ignore parse errors on pings
      }
    };

    es.addEventListener('progress', handleEvent);
    es.addEventListener('completed', handleEvent);
    es.addEventListener('cancelled', handleEvent);
    es.addEventListener('failed', handleEvent);

    return () => {
      es.close();
      sseRef.current = null;
    };
  }, [activeJob?.id, activeJob?.status, activeJob?.timeline_id, loadUniverse, loadTimelineData]);

  const refreshAll = async () => {
    await loadUniverse();
    if (selectedTimelineId) {
      await loadTimelineData(selectedTimelineId);
    }
  };

  const handleStepSync = async (ticks: number) => {
    if (!selectedTimelineId) return;
    setError('');
    try {
      await api.simulate(selectedTimelineId, ticks, true);
      await refreshAll();
    } catch (err) {
      setError(err instanceof APIClientError ? err.message : 'Simulation step failed');
    }
  };

  const handleRunAsync = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!selectedTimelineId) return;
    setError('');
    try {
      const res = await api.simulate(selectedTimelineId, simTicks, false);
      setActiveJob(res.job);
    } catch (err) {
      setError(err instanceof APIClientError ? err.message : 'Failed to start simulation job');
    }
  };

  const handleCancelJob = async () => {
    if (!activeJob) return;
    try {
      const res = await api.cancelJob(activeJob.id);
      setActiveJob(res.job);
    } catch (err) {
      setError(err instanceof APIClientError ? err.message : 'Failed to cancel job');
    }
  };

  const handleReplayVerify = async () => {
    if (!selectedTimelineId) return;
    setError('');
    try {
      const res = await api.replayTimeline(selectedTimelineId);
      setReplayResult(res.verification);
    } catch (err) {
      setError(err instanceof APIClientError ? err.message : 'Replay verification failed');
    }
  };

  const handleFork = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!selectedTimelineId) return;
    setError('');
    try {
      const res = await api.forkTimeline(selectedTimelineId, {
        name: forkName,
        description: forkDesc,
        fork_tick: forkTick,
      });
      setShowForkModal(false);
      setForkName('');
      setForkDesc('');
      await loadUniverse();
      setSelectedTimelineId(res.timeline.id);
    } catch (err) {
      setError(err instanceof APIClientError ? err.message : 'Failed to fork timeline');
    }
  };

  const handleRenameTimeline = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!selectedTimelineId) return;
    try {
      await api.updateTimeline(selectedTimelineId, { name: renameTlName });
      setShowRenameTl(false);
      await refreshAll();
    } catch (err) {
      setError(err instanceof APIClientError ? err.message : 'Failed to rename timeline');
    }
  };

  const handleToggleArchiveTimeline = async () => {
    if (!detail) return;
    try {
      await api.updateTimeline(detail.timeline.id, {
        status: detail.timeline.status === 'active' ? 'archived' : 'active',
      });
      await refreshAll();
    } catch (err) {
      setError(err instanceof APIClientError ? err.message : 'Failed to update timeline status');
    }
  };

  const handleDeleteTimeline = async () => {
    if (!detail) return;
    try {
      await api.deleteTimeline(detail.timeline.id);
      setConfirmDeleteTl(false);
      setSelectedTimelineId('');
      await loadUniverse();
    } catch (err) {
      setConfirmDeleteTl(false);
      setError(err instanceof APIClientError ? err.message : 'Failed to delete timeline');
    }
  };

  const handleUpdateUniverse = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!universe) return;
    try {
      await api.updateUniverse(universe.id, {
        name: editUnivName,
        description: editUnivDesc,
        seed: editUnivSeed,
      });
      setShowEditUniverse(false);
      await refreshAll();
    } catch (err) {
      setError(err instanceof APIClientError ? err.message : 'Failed to update universe');
    }
  };

  const handleExport = async () => {
    if (!universe) return;
    try {
      const doc = await api.exportUniverse(universe.id);
      const blob = new Blob([JSON.stringify(doc, null, 2)], { type: 'application/json' });
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = `${universe.name.toLowerCase().replace(/[^a-z0-9]+/g, '-')}-export.json`;
      a.click();
      URL.revokeObjectURL(url);
    } catch (err) {
      setError(err instanceof APIClientError ? err.message : 'Export failed');
    }
  };

  const openShareModal = async () => {
    if (!universe) return;
    setShowShareModal(true);
    try {
      const res = await api.listShares(universe.id);
      setShares(res.shares || []);
    } catch (err) {
      setError(err instanceof APIClientError ? err.message : 'Failed to load shares');
    }
  };

  const handleAddShare = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!universe || !shareUser.trim()) return;
    try {
      await api.shareUniverse(universe.id, shareUser.trim());
      setShareUser('');
      const res = await api.listShares(universe.id);
      setShares(res.shares || []);
    } catch (err) {
      setError(err instanceof APIClientError ? err.message : 'Failed to share universe');
    }
  };

  const handleRevokeShare = async (userId: string) => {
    if (!universe) return;
    try {
      await api.revokeShare(universe.id, userId);
      const res = await api.listShares(universe.id);
      setShares(res.shares || []);
    } catch (err) {
      setError(err instanceof APIClientError ? err.message : 'Failed to revoke share');
    }
  };

  if (loading) return <LoadingState label="Loading universe workspace..." />;
  if (!universe) return <ErrorBanner message={error || 'Universe not found'} />;

  const canEdit = universe.access_role === 'owner';
  const tl = detail?.timeline;

  const chartData = snapshots.map((s) => ({
    tick: s.tick,
    population: s.summary.total_population,
    food: s.summary.total_food,
    energy: s.summary.total_energy,
    materials: s.summary.total_materials,
    stability: s.summary.avg_stability,
    technology: s.summary.avg_technology,
  }));

  const isJobActive = activeJob && (activeJob.status === 'queued' || activeJob.status === 'running');
  const jobPercent =
    activeJob && activeJob.target_ticks > 0
      ? Math.min(100, Math.round((activeJob.completed_ticks / activeJob.target_ticks) * 100))
      : 0;

  return (
    <div className="space-y-6">
      {/* Top Universe Header */}
      <div className="flex flex-col gap-4 lg:flex-row lg:items-center lg:justify-between">
        <div className="space-y-1">
          <div className="flex flex-wrap items-center gap-2">
            <h1 className="text-2xl font-bold tracking-tight">{universe.name}</h1>
            <Badge tone={canEdit ? 'cyan' : 'amber'}>{canEdit ? 'Owner' : 'Read-only'}</Badge>
            <span className="text-xs font-mono text-slate-500">Seed: {universe.seed}</span>
          </div>
          <p className="text-sm text-slate-600 dark:text-slate-400">
            {universe.description || 'No universe description.'}
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Link to={`/universes/${universe.id}/compare`}>
            <Button variant="secondary" size="sm">
              <GitCompare className="h-4 w-4" /> Compare Timelines
            </Button>
          </Link>
          <Button variant="secondary" size="sm" onClick={() => void handleExport()}>
            <Download className="h-4 w-4" /> Export JSON
          </Button>
          {canEdit && (
            <>
              <Button variant="secondary" size="sm" onClick={() => void openShareModal()}>
                <Share2 className="h-4 w-4" /> Share
              </Button>
              <Button variant="secondary" size="sm" onClick={() => setShowEditUniverse(true)}>
                Edit Metadata
              </Button>
            </>
          )}
        </div>
      </div>

      <ErrorBanner message={error} onDismiss={() => setError('')} />

      {/* Interactive Timeline Graph */}
      <Card className="p-4 space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h2 className="text-base font-semibold">Timeline Branching Graph ({timelines.length})</h2>
            <p className="text-xs text-slate-500">Click any timeline node to inspect, simulate, or branch from it.</p>
          </div>
          {tl && canEdit && (
            <div className="flex flex-wrap items-center gap-2">
              <Button
                size="sm"
                onClick={() => {
                  setForkTick(tl.current_tick);
                  setShowForkModal(true);
                }}
              >
                <GitBranch className="h-4 w-4" /> Fork Branch
              </Button>
              <Button size="sm" variant="secondary" onClick={() => setShowRenameTl(true)}>
                Rename
              </Button>
              <Button size="sm" variant="secondary" onClick={() => void handleToggleArchiveTimeline()}>
                {tl.status === 'active' ? (
                  <>
                    <Archive className="h-3.5 w-3.5" /> Archive
                  </>
                ) : (
                  <>
                    <RotateCcw className="h-3.5 w-3.5" /> Restore
                  </>
                )}
              </Button>
              {!tl.is_root && (
                <Button size="sm" variant="danger" onClick={() => setConfirmDeleteTl(true)}>
                  <Trash2 className="h-3.5 w-3.5" /> Delete
                </Button>
              )}
            </div>
          )}
        </div>

        <TimelineGraph
          timelines={timelines}
          selectedTimelineId={selectedTimelineId}
          onSelectTimeline={setSelectedTimelineId}
        />
      </Card>

      {/* Simulation Control Panel */}
      {tl && (
        <Card className="p-4 space-y-4">
          <div className="flex flex-col gap-4 lg:flex-row lg:items-center lg:justify-between">
            <div className="space-y-1">
              <div className="flex items-center gap-2">
                <h2 className="text-base font-semibold">Active Timeline: {tl.name}</h2>
                <Badge tone={tl.status === 'active' ? 'emerald' : 'amber'}>{tl.status}</Badge>
              </div>
              <p className="text-xs font-mono text-slate-500">
                Current Tick: {tl.current_tick} · Fork Tick: {tl.fork_tick} · Factions: {detail?.factions.length ?? 0}
              </p>
            </div>

            <div className="flex flex-wrap items-center gap-2">
              {canEdit && tl.status === 'active' && (
                <>
                  <Button
                    size="sm"
                    variant="secondary"
                    disabled={Boolean(isJobActive)}
                    onClick={() => void handleStepSync(1)}
                  >
                    <Play className="h-3.5 w-3.5" /> Step +1
                  </Button>
                  <Button
                    size="sm"
                    variant="secondary"
                    disabled={Boolean(isJobActive)}
                    onClick={() => void handleStepSync(10)}
                  >
                    <Play className="h-3.5 w-3.5" /> Step +10
                  </Button>
                  <form onSubmit={handleRunAsync} className="flex items-center gap-1.5">
                    <input
                      type="number"
                      aria-label="Ticks to simulate"
                      min={1}
                      max={1000}
                      value={simTicks}
                      onChange={(e) => setSimTicks(Number(e.target.value) || 1)}
                      className="w-20 rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs font-mono dark:border-slate-700 dark:bg-slate-950"
                    />
                    <Button type="submit" size="sm" disabled={Boolean(isJobActive)}>
                      Run Async
                    </Button>
                  </form>
                </>
              )}
              <Button size="sm" variant="ghost" onClick={() => void handleReplayVerify()}>
                <ShieldCheck className="h-4 w-4 text-emerald-500" /> Verify Replay
              </Button>
            </div>
          </div>

          {activeJob && (
            <div className="rounded-lg border border-slate-200 bg-slate-50 p-3 space-y-2 dark:border-slate-800 dark:bg-slate-950">
              <div className="flex items-center justify-between text-xs">
                <span className="font-medium">
                  Simulation Job ({activeJob.status}): {activeJob.completed_ticks} / {activeJob.target_ticks} ticks ({jobPercent}%)
                </span>
                {isJobActive && (
                  <Button size="sm" variant="danger" onClick={() => void handleCancelJob()}>
                    <Square className="h-3 w-3" /> Cancel Job
                  </Button>
                )}
              </div>
              <div className="h-2 w-full rounded-full bg-slate-200 dark:bg-slate-800 overflow-hidden">
                <div
                  className="h-full bg-cyan-500 transition-all duration-200"
                  style={{ width: `${jobPercent}%` }}
                />
              </div>
              {activeJob.error_message && (
                <p className="text-xs text-rose-500">{activeJob.error_message}</p>
              )}
            </div>
          )}

          {replayResult && (
            <div className="rounded-lg border border-emerald-400/50 bg-emerald-500/10 p-3 text-xs flex flex-wrap items-center justify-between gap-2">
              <span className="flex items-center gap-1.5 font-medium text-emerald-700 dark:text-emerald-300">
                <CheckCircle2 className="h-4 w-4" />
                Deterministic Replay {replayResult.consistent ? 'Verified' : 'Mismatch'} ({replayResult.ticks_verified} ticks re-simulated)
              </span>
              <span className="font-mono text-slate-500">Hash: {replayResult.final_state_hash.slice(0, 20)}...</span>
            </div>
          )}
        </Card>
      )}

      {/* Workspace Tabs */}
      {detail && (
        <div className="space-y-4">
          <div className="flex flex-wrap gap-1 border-b border-slate-200 dark:border-slate-800">
            {[
              { id: 'charts', label: 'Overview & Charts' },
              { id: 'factions', label: 'Factions & Diplomacy' },
              { id: 'rules', label: 'Rules & Config' },
              { id: 'events', label: 'Events & History' },
              { id: 'snapshots', label: 'Snapshot Inspector' },
            ].map((t) => (
              <button
                key={t.id}
                type="button"
                onClick={() => setActiveTab(t.id as WorkspaceTab)}
                className={`px-4 py-2 text-sm font-medium border-b-2 transition-colors ${
                  activeTab === t.id
                    ? 'border-cyan-500 text-cyan-600 dark:text-cyan-400'
                    : 'border-transparent text-slate-500 hover:text-slate-800 dark:hover:text-slate-200'
                }`}
              >
                {t.label}
              </button>
            ))}
          </div>

          {activeTab === 'charts' && (
            <div className="grid gap-4 lg:grid-cols-2">
              <Card className="p-5 space-y-3">
                <h3 className="text-sm font-semibold">Population & Resource Trajectory</h3>
                <div className="h-72">
                  <ResponsiveContainer width="100%" height="100%">
                    <LineChart data={chartData}>
                      <CartesianGrid strokeDasharray="3 3" stroke="#334155" opacity={0.25} />
                      <XAxis dataKey="tick" tick={{ fontSize: 11 }} />
                      <YAxis tick={{ fontSize: 11 }} />
                      <Tooltip />
                      <Legend />
                      <Line type="monotone" dataKey="population" stroke="#06b6d4" strokeWidth={2} dot={false} />
                      <Line type="monotone" dataKey="food" stroke="#10b981" strokeWidth={2} dot={false} />
                      <Line type="monotone" dataKey="energy" stroke="#f59e0b" strokeWidth={2} dot={false} />
                      <Line type="monotone" dataKey="materials" stroke="#8b5cf6" strokeWidth={2} dot={false} />
                    </LineChart>
                  </ResponsiveContainer>
                </div>
              </Card>

              <Card className="p-5 space-y-3">
                <h3 className="text-sm font-semibold">Average Stability & Technology</h3>
                <div className="h-72">
                  <ResponsiveContainer width="100%" height="100%">
                    <LineChart data={chartData}>
                      <CartesianGrid strokeDasharray="3 3" stroke="#334155" opacity={0.25} />
                      <XAxis dataKey="tick" tick={{ fontSize: 11 }} />
                      <YAxis domain={[0, 1000]} tick={{ fontSize: 11 }} />
                      <Tooltip />
                      <Legend />
                      <Line type="monotone" dataKey="stability" stroke="#ec4899" strokeWidth={2} dot={false} />
                      <Line type="monotone" dataKey="technology" stroke="#3b82f6" strokeWidth={2} dot={false} />
                    </LineChart>
                  </ResponsiveContainer>
                </div>
              </Card>
            </div>
          )}

          {activeTab === 'factions' && (
            <FactionsTab
              timeline={detail.timeline}
              factions={detail.factions}
              relationships={detail.relationships}
              canEdit={canEdit}
              onRefresh={refreshAll}
              onError={setError}
            />
          )}

          {activeTab === 'rules' && (
            <RulesTab
              timeline={detail.timeline}
              factions={detail.factions}
              rules={detail.rules}
              canEdit={canEdit}
              onRefresh={refreshAll}
              onError={setError}
            />
          )}

          {activeTab === 'events' && (
            <EventsTab
              timeline={detail.timeline}
              factions={detail.factions}
              scheduledEvents={scheduledEvents}
              conditionalEvents={conditionalEvents}
              executions={executions}
              canEdit={canEdit}
              onRefresh={refreshAll}
              onError={setError}
            />
          )}

          {activeTab === 'snapshots' && (
            <SnapshotsTab
              snapshots={snapshots}
              selectedTick={inspectTick}
              onSelectTick={setInspectTick}
            />
          )}
        </div>
      )}

      {/* Fork Modal */}
      {showForkModal && tl && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/60 p-4 backdrop-blur-sm" role="dialog" aria-modal="true">
          <Card className="w-full max-w-md p-6 space-y-4">
            <h3 className="text-lg font-semibold">Fork Timeline from "{tl.name}"</h3>
            <form onSubmit={handleFork} className="space-y-4">
              <InputField
                label="Branch Name"
                required
                placeholder="e.g., Cooperative Future"
                value={forkName}
                onChange={(e) => setForkName(e.target.value)}
              />
              <InputField
                label="Description"
                placeholder="Alternative policy branch..."
                value={forkDesc}
                onChange={(e) => setForkDesc(e.target.value)}
              />
              <InputField
                label={`Fork Tick (0 to ${tl.current_tick})`}
                type="number"
                min={0}
                max={tl.current_tick}
                value={forkTick}
                onChange={(e) => setForkTick(Number(e.target.value))}
              />
              <div className="flex justify-end gap-2">
                <Button type="button" variant="secondary" onClick={() => setShowForkModal(false)}>
                  Cancel
                </Button>
                <Button type="submit">Create Branch</Button>
              </div>
            </form>
          </Card>
        </div>
      )}

      {/* Rename Timeline Modal */}
      {showRenameTl && tl && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/60 p-4 backdrop-blur-sm" role="dialog" aria-modal="true">
          <Card className="w-full max-w-md p-6 space-y-4">
            <h3 className="text-lg font-semibold">Rename Timeline</h3>
            <form onSubmit={handleRenameTimeline} className="space-y-4">
              <InputField
                label="Timeline Name"
                required
                value={renameTlName}
                onChange={(e) => setRenameTlName(e.target.value)}
              />
              <div className="flex justify-end gap-2">
                <Button type="button" variant="secondary" onClick={() => setShowRenameTl(false)}>
                  Cancel
                </Button>
                <Button type="submit">Save Name</Button>
              </div>
            </form>
          </Card>
        </div>
      )}

      {/* Edit Universe Modal */}
      {showEditUniverse && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/60 p-4 backdrop-blur-sm" role="dialog" aria-modal="true">
          <Card className="w-full max-w-md p-6 space-y-4">
            <h3 className="text-lg font-semibold">Edit Universe Metadata</h3>
            <form onSubmit={handleUpdateUniverse} className="space-y-4">
              <InputField
                label="Name"
                required
                value={editUnivName}
                onChange={(e) => setEditUnivName(e.target.value)}
              />
              <InputField
                label="Description"
                value={editUnivDesc}
                onChange={(e) => setEditUnivDesc(e.target.value)}
              />
              <InputField
                label="Simulation Seed"
                type="number"
                value={editUnivSeed}
                onChange={(e) => setEditUnivSeed(Number(e.target.value))}
              />
              <div className="flex justify-end gap-2">
                <Button type="button" variant="secondary" onClick={() => setShowEditUniverse(false)}>
                  Cancel
                </Button>
                <Button type="submit">Save Universe</Button>
              </div>
            </form>
          </Card>
        </div>
      )}

      {/* Share Universe Modal */}
      {showShareModal && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/60 p-4 backdrop-blur-sm" role="dialog" aria-modal="true">
          <Card className="w-full max-w-md p-6 space-y-4">
            <h3 className="text-lg font-semibold">Read-Only Universe Sharing</h3>
            <form onSubmit={handleAddShare} className="flex gap-2 items-end">
              <div className="flex-1">
                <InputField
                  label="Username or Email"
                  required
                  placeholder="bob"
                  value={shareUser}
                  onChange={(e) => setShareUser(e.target.value)}
                />
              </div>
              <Button type="submit" size="sm">
                Share
              </Button>
            </form>
            <div className="space-y-2 max-h-48 overflow-y-auto">
              {shares.length === 0 ? (
                <p className="text-xs text-slate-500">Not shared with anyone yet.</p>
              ) : (
                shares.map((s) => (
                  <div key={s.id} className="flex items-center justify-between text-xs border border-slate-200 dark:border-slate-800 rounded p-2">
                    <span>
                      {s.username} ({s.email}) · <Badge tone="amber">read</Badge>
                    </span>
                    <button
                      type="button"
                      onClick={() => void handleRevokeShare(s.shared_with_user_id)}
                      className="text-rose-500 hover:underline"
                    >
                      Revoke
                    </button>
                  </div>
                ))
              )}
            </div>
            <div className="flex justify-end">
              <Button variant="secondary" onClick={() => setShowShareModal(false)}>
                Close
              </Button>
            </div>
          </Card>
        </div>
      )}

      <ConfirmDialog
        open={confirmDeleteTl}
        title="Delete Timeline"
        message={`Delete branch "${tl?.name}" permanently? Child branches must be deleted first.`}
        confirmLabel="Delete Branch"
        onConfirm={() => void handleDeleteTimeline()}
        onCancel={() => setConfirmDeleteTl(false)}
      />
    </div>
  );
}

import { useCallback, useEffect, useMemo, useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { CartesianGrid, Line, LineChart, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts';
import { api, errorMessage } from '../api/client';
import type { CompareResponse, EngineState, Snapshot, Timeline, TimelineEvent, UniverseDetail } from '../api/types';
import { useAuth } from '../auth/AuthContext';
import { ComparisonView } from '../components/ComparisonView';
import { PublicHeader } from '../components/Layout';
import { TimelineGraph } from '../components/TimelineGraph';
import {
  Badge,
  Button,
  Card,
  EmptyState,
  ErrorState,
  InlineError,
  LoadingState,
} from '../components/ui';
import { formatDateTime, formatNumber, formatSigned } from '../lib/format';
import { formatDate } from '../lib/format';

interface Point {
  tick: number;
  population: number;
  food: number;
  energy: number;
  materials: number;
  technology: number;
  stability: number;
}

function totals(state: EngineState): Omit<Point, 'tick'> {
  return state.factions.reduce(
    (acc, f) => ({
      population: acc.population + f.population,
      food: acc.food + f.food,
      energy: acc.energy + f.energy,
      materials: acc.materials + f.materials,
      technology: acc.technology + f.technology,
      stability: acc.stability + f.stability,
    }),
    { population: 0, food: 0, energy: 0, materials: 0, technology: 0, stability: 0 },
  );
}

export function SharedPage() {
  const { token } = useParams<{ token: string }>();
  const { user } = useAuth();
  const [detail, setDetail] = useState<UniverseDetail | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [selectedTimelineId, setSelectedTimelineId] = useState('');
  const [events, setEvents] = useState<TimelineEvent[]>([]);
  const [snapshots, setSnapshots] = useState<Snapshot[]>([]);
  const [tick, setTick] = useState(0);
  const [snapshot, setSnapshot] = useState<(Snapshot & { state: EngineState }) | null>(null);
  const [snapshotError, setSnapshotError] = useState<string | null>(null);
  const [compareIds, setCompareIds] = useState<string[]>([]);
  const [compareResult, setCompareResult] = useState<CompareResponse | null>(null);
  const [compareError, setCompareError] = useState<string | null>(null);
  const [comparing, setComparing] = useState(false);

  const load = useCallback(async () => {
    if (!token) return;
    setLoading(true);
    setError(null);
    try {
      const d = await api.shared.get(token);
      setDetail(d);
      const root = d.timelines.find((t) => t.parent_timeline_id === null) ?? d.timelines[0];
      if (root) {
        setSelectedTimelineId(root.id);
        setCompareIds(d.timelines.slice(0, 2).map((t) => t.id));
      }
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setLoading(false);
    }
  }, [token]);

  useEffect(() => {
    void load();
  }, [load]);

  useEffect(() => {
    if (!token || !selectedTimelineId || !detail) return;
    const tl = detail.timelines.find((t) => t.id === selectedTimelineId);
    if (!tl) return;
    let cancelled = false;
    setEvents([]);
    setSnapshots([]);
    setTick(tl.current_tick);
    setSnapshot(null);
    setSnapshotError(null);
    Promise.all([
      api.shared.events(token, selectedTimelineId),
      api.shared.snapshots(token, selectedTimelineId, { includeState: true }),
    ])
      .then(([evs, snaps]) => {
        if (cancelled) return;
        setEvents(evs);
        setSnapshots(snaps.snapshots);
      })
      .catch((err) => {
        if (!cancelled) setSnapshotError(errorMessage(err));
      });
    return () => {
      cancelled = true;
    };
  }, [token, selectedTimelineId, detail]);

  useEffect(() => {
    if (!token || !selectedTimelineId) return;
    let cancelled = false;
    setSnapshotError(null);
    api.shared
      .snapshot(token, selectedTimelineId, tick)
      .then((s) => {
        if (!cancelled) setSnapshot(s);
      })
      .catch((err) => {
        if (!cancelled) setSnapshotError(errorMessage(err));
      });
    return () => {
      cancelled = true;
    };
  }, [token, selectedTimelineId, tick]);

  const chartData = useMemo<Point[]>(
    () =>
      snapshots
        .filter((s) => s.state)
        .map((s) => ({ tick: s.tick, ...totals(s.state as EngineState) })),
    [snapshots],
  );

  const runCompare = async () => {
    if (!token) return;
    if (compareIds.length < 2) {
      setCompareError('Select at least two timelines.');
      return;
    }
    setComparing(true);
    setCompareError(null);
    try {
      setCompareResult(await api.shared.compare(token, { timeline_ids: compareIds }));
    } catch (err) {
      setCompareError(errorMessage(err));
      setCompareResult(null);
    } finally {
      setComparing(false);
    }
  };

  const headerRight = user ? (
    <Link to="/">
      <Button size="sm" variant="outline">Dashboard</Button>
    </Link>
  ) : (
    <Link to="/login">
      <Button size="sm" variant="outline">Sign in</Button>
    </Link>
  );

  if (loading) {
    return (
      <div className="min-h-screen">
        <PublicHeader right={headerRight} />
        <LoadingState label="Loading shared universe…" />
      </div>
    );
  }
  if (error || !detail) {
    return (
      <div className="min-h-screen">
        <PublicHeader right={headerRight} />
        <div className="mx-auto max-w-3xl px-4 py-10">
          <ErrorState title="Shared universe unavailable" message={error ?? 'This link is invalid or has been revoked.'} />
        </div>
      </div>
    );
  }

  const { universe, factions, timelines } = detail;
  const selected = timelines.find((t) => t.id === selectedTimelineId);
  const selectedTimeline: Timeline | undefined = selected;

  return (
    <div className="min-h-screen">
      <PublicHeader right={headerRight} />
      <main className="mx-auto max-w-7xl space-y-5 px-4 py-6 sm:px-6 lg:px-8">
        <div className="rounded-lg border border-sky-200 bg-sky-50 px-4 py-3 text-sm text-sky-800 dark:border-sky-900 dark:bg-sky-950/40 dark:text-sky-200">
          Read-only shared view · {universe.name} · you cannot modify this universe.
        </div>

        <div>
          <h1 className="text-2xl font-bold tracking-tight sm:text-3xl">{universe.name}</h1>
          <p className="mt-1 text-sm text-slate-500 dark:text-slate-400">{universe.description || 'No description.'}</p>
          <div className="mt-3 flex flex-wrap gap-x-5 gap-y-1 text-xs text-slate-500 dark:text-slate-400">
            <span>Seed <span className="font-mono text-slate-800 dark:text-slate-200">{formatNumber(universe.seed)}</span></span>
            <span>Schema v{universe.schema_version}</span>
            <span>Created {formatDate(universe.created_at)}</span>
            <span>{factions.length} faction(s)</span>
            <span>{timelines.length} timeline(s)</span>
          </div>
        </div>

        <Card className="space-y-3">
          <h2 className="text-base font-semibold">Timeline graph</h2>
          <TimelineGraph
            timelines={timelines}
            currentTimelineId={selectedTimelineId}
            height={250}
            onSelect={(id) => setSelectedTimelineId(id)}
          />
          <div className="flex flex-wrap gap-2">
            {timelines.map((t) => (
              <button
                key={t.id}
                type="button"
                onClick={() => setSelectedTimelineId(t.id)}
                className={`rounded-lg border px-3 py-1.5 text-xs font-medium transition ${
                  t.id === selectedTimelineId
                    ? 'border-brand-500 bg-brand-50 text-brand-700 dark:bg-brand-950/50 dark:text-brand-200'
                    : 'hover:bg-slate-50 dark:hover:bg-slate-800'
                }`}
              >
                {t.name} · tick {t.current_tick}
              </button>
            ))}
          </div>
        </Card>

        {selectedTimeline && (
          <div className="grid gap-5 xl:grid-cols-2">
            <Card className="space-y-4">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div>
                  <h2 className="text-base font-semibold">{selectedTimeline.name} · state inspector</h2>
                  <p className="text-xs text-slate-500 dark:text-slate-400">
                    Tick {tick} of {selectedTimeline.current_tick}
                    {selectedTimeline.parent_timeline_id ? ` · fork @ ${selectedTimeline.fork_tick}` : ' · root timeline'}
                  </p>
                </div>
                <input
                  type="range"
                  aria-label="Snapshot tick"
                  min={0}
                  max={selectedTimeline.current_tick}
                  value={tick}
                  onChange={(e) => setTick(Number(e.target.value))}
                  className="w-40 accent-brand-600"
                />
              </div>
              {snapshotError && <InlineError message={snapshotError} />}
              {snapshot && (
                <div className="space-y-2">
                  <div className="break-all rounded-lg bg-slate-50 px-3 py-2 font-mono text-[11px] text-slate-600 dark:bg-slate-950 dark:text-slate-300">
                    SHA-256 {snapshot.state_hash}
                  </div>
                  <div className="overflow-x-auto rounded-lg border">
                    <table className="w-full text-left text-xs">
                      <thead className="bg-slate-50 text-[11px] uppercase tracking-wide text-slate-400 dark:bg-slate-800/60">
                        <tr>
                          <th className="px-2.5 py-2">Faction</th>
                          <th className="px-2.5 py-2">Pop</th>
                          <th className="px-2.5 py-2">Food</th>
                          <th className="px-2.5 py-2">Energy</th>
                          <th className="px-2.5 py-2">Materials</th>
                          <th className="px-2.5 py-2">Tech</th>
                          <th className="px-2.5 py-2">Stability</th>
                        </tr>
                      </thead>
                      <tbody>
                        {snapshot.state.factions.map((f) => (
                          <tr key={f.id} className="border-t">
                            <td className="px-2.5 py-2 font-medium">{f.name}</td>
                            <td className="px-2.5 py-2 font-mono">{formatNumber(f.population)}</td>
                            <td className="px-2.5 py-2 font-mono">{formatNumber(f.food)}</td>
                            <td className="px-2.5 py-2 font-mono">{formatNumber(f.energy)}</td>
                            <td className="px-2.5 py-2 font-mono">{formatNumber(f.materials)}</td>
                            <td className="px-2.5 py-2 font-mono">{f.technology}</td>
                            <td className="px-2.5 py-2 font-mono">{f.stability}</td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                  {snapshot.state.relationships.length > 0 && (
                    <div className="flex flex-wrap gap-1.5">
                      {snapshot.state.relationships.map((r) => (
                        <Badge key={`${r.source}-${r.target}`} tone={r.status === 'cooperation' ? 'success' : r.status === 'hostility' ? 'danger' : 'neutral'}>
                          {r.source} → {r.target}: {formatSigned(r.score)}
                        </Badge>
                      ))}
                    </div>
                  )}
                </div>
              )}
            </Card>

            <Card className="space-y-3">
              <h2 className="text-base font-semibold">Population history</h2>
              {chartData.length <= 1 ? (
                <p className="py-10 text-center text-sm text-slate-500 dark:text-slate-400">No simulation history yet.</p>
              ) : (
                <div className="h-64 w-full">
                  <ResponsiveContainer width="100%" height="100%">
                    <LineChart data={chartData} margin={{ top: 8, right: 16, left: 0, bottom: 0 }}>
                      <CartesianGrid strokeDasharray="3 3" stroke="currentColor" className="text-slate-200 dark:text-slate-800" />
                      <XAxis dataKey="tick" tick={{ fontSize: 11 }} stroke="currentColor" className="text-slate-400" />
                      <YAxis tick={{ fontSize: 11 }} width={60} stroke="currentColor" className="text-slate-400" />
                      <Tooltip contentStyle={{ fontSize: 12, borderRadius: 8, border: '1px solid #cbd5e1', background: '#ffffff', color: '#0f172a' }} formatter={(v: number) => formatNumber(v)} labelFormatter={(t) => `Tick ${t}`} />
                      <Line type="monotone" dataKey="population" stroke="#6366f1" strokeWidth={2} dot={false} />
                    </LineChart>
                  </ResponsiveContainer>
                </div>
              )}
              <div>
                <h3 className="mb-2 text-sm font-semibold">Events</h3>
                {events.length === 0 ? (
                  <p className="text-xs text-slate-500 dark:text-slate-400">No events on this timeline.</p>
                ) : (
                  <ul className="space-y-1.5">
                    {events.map((ev) => (
                      <li key={ev.id} className="rounded-lg border p-2.5 text-xs">
                        <div className="flex flex-wrap items-center gap-1.5">
                          <span className="font-semibold">{ev.name}</span>
                          <Badge tone={ev.status === 'executed' ? 'success' : ev.status === 'pending' ? 'info' : ev.status === 'missed' ? 'danger' : 'neutral'}>{ev.status}</Badge>
                          {ev.execution_ticks.length > 0 && <span className="text-emerald-700 dark:text-emerald-300">tick {ev.execution_ticks.join(', ')}</span>}
                        </div>
                        <p className="mt-1 text-slate-500 dark:text-slate-400">
                          {ev.trigger_type === 'scheduled' ? `Scheduled @ ${ev.scheduled_tick}` : 'Conditional'} · {ev.description || 'No description'}
                        </p>
                      </li>
                    ))}
                  </ul>
                )}
              </div>
            </Card>
          </div>
        )}

        {timelines.length >= 2 && (
          <Card className="space-y-4">
            <div>
              <h2 className="text-base font-semibold">Compare timelines</h2>
              <p className="text-xs text-slate-500 dark:text-slate-400">Select two or more timelines to compare read-only outcomes.</p>
            </div>
            <div className="flex flex-wrap gap-2">
              {timelines.map((t) => {
                const checked = compareIds.includes(t.id);
                return (
                  <label key={t.id} className="inline-flex cursor-pointer items-center gap-2 rounded-lg border px-3 py-1.5 text-xs">
                    <input
                      type="checkbox"
                      checked={checked}
                      onChange={(e) =>
                        setCompareIds((prev) => (e.target.checked ? [...prev, t.id] : prev.filter((id) => id !== t.id)))
                      }
                      className="h-3.5 w-3.5 rounded border-slate-300 text-brand-600 dark:border-slate-600 dark:bg-slate-900"
                    />
                    {t.name} (tick {t.current_tick})
                  </label>
                );
              })}
            </div>
            <InlineError message={compareError} />
            <Button onClick={() => void runCompare()} loading={comparing} disabled={compareIds.length < 2}>
              Compare selected timelines
            </Button>
          </Card>
        )}

        {compareResult && <ComparisonView result={compareResult} />}

        {timelines.length === 0 && <EmptyState title="No timelines" description="This shared universe has no timelines yet." />}

        <p className="pb-8 text-center text-xs text-slate-400">
          Read-only snapshot · last updated {formatDateTime(universe.updated_at)}
        </p>
      </main>
    </div>
  );
}

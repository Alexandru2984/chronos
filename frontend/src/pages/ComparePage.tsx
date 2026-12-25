import { useCallback, useEffect, useRef, useState } from 'react';
import { Link, useSearchParams } from 'react-router-dom';
import { api, errorMessage } from '../api/client';
import type { CompareResponse, Timeline, Universe } from '../api/types';
import { ComparisonView } from '../components/ComparisonView';
import {
  Badge,
  Button,
  Card,
  EmptyState,
  ErrorState,
  InlineError,
  Input,
  LoadingState,
  PageHeader,
  Select,
} from '../components/ui';
import { formatDate } from '../lib/format';

export function ComparePage() {
  const [searchParams, setSearchParams] = useSearchParams();
  const [universes, setUniverses] = useState<Universe[]>([]);
  const [universesLoading, setUniversesLoading] = useState(true);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [universeId, setUniverseId] = useState('');
  const [timelines, setTimelines] = useState<Timeline[]>([]);
  const [timelinesLoading, setTimelinesLoading] = useState(false);
  const [selectedIds, setSelectedIds] = useState<string[]>([]);
  const [tickInput, setTickInput] = useState(searchParams.get('tick') ?? '');
  const [result, setResult] = useState<CompareResponse | null>(null);
  const [comparing, setComparing] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const autoRan = useRef(false);

  const queryTimelines = useRef((searchParams.get('timelines') ?? '').split(',').filter(Boolean));

  const loadUniverses = useCallback(async () => {
    setUniversesLoading(true);
    setLoadError(null);
    try {
      const list = await api.universes.list(false);
      setUniverses(list);
      const wanted = searchParams.get('universe');
      const chosen = list.find((u) => u.id === wanted) ?? list[0];
      if (chosen) {
        setUniverseId(chosen.id);
        if (wanted === chosen.id) {
          setSelectedIds(queryTimelines.current);
        }
      }
    } catch (err) {
      setLoadError(errorMessage(err));
    } finally {
      setUniversesLoading(false);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    void loadUniverses();
  }, [loadUniverses]);

  useEffect(() => {
    if (!universeId) return;
    let cancelled = false;
    setTimelinesLoading(true);
    api.timelines
      .list(universeId)
      .then((list) => {
        if (cancelled) return;
        setTimelines(list);
        setSelectedIds((prev) => prev.filter((id) => list.some((t) => t.id === id)));
      })
      .catch((err) => {
        if (!cancelled) setError(errorMessage(err));
      })
      .finally(() => {
        if (!cancelled) setTimelinesLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [universeId]);

  const runCompare = useCallback(
    async (ids: string[], uId: string) => {
      if (ids.length < 2) {
        setError('Select at least two timelines to compare.');
        return;
      }
      if (ids.length > 8) {
        setError('You can compare at most eight timelines at once.');
        return;
      }
      let tick: number | undefined;
      if (tickInput.trim() !== '') {
        tick = Number(tickInput);
        if (!Number.isInteger(tick) || tick < 0) {
          setError('Tick must be a non-negative integer, or leave it empty to compare at the earliest current tick.');
          return;
        }
      }
      setComparing(true);
      setError(null);
      try {
        const res = await api.compare({ timeline_ids: ids, tick });
        setResult(res);
        const params: Record<string, string> = { universe: uId, timelines: ids.join(',') };
        if (tick !== undefined) params.tick = String(tick);
        setSearchParams(params, { replace: true });
      } catch (err) {
        setError(errorMessage(err));
        setResult(null);
      } finally {
        setComparing(false);
      }
    },
    [tickInput, setSearchParams],
  );

  useEffect(() => {
    if (autoRan.current || timelinesLoading || !universeId) return;
    if (queryTimelines.current.length >= 2) {
      const valid = queryTimelines.current.filter((id) => timelines.some((t) => t.id === id));
      if (valid.length >= 2 && valid.length === queryTimelines.current.length) {
        autoRan.current = true;
        setSelectedIds(valid);
        void runCompare(valid, universeId);
      }
    }
  }, [timelines, timelinesLoading, universeId, runCompare]);

  if (universesLoading) return <LoadingState label="Loading compare workspace…" />;
  if (loadError) return <ErrorState message={loadError} onRetry={() => void loadUniverses()} />;
  if (universes.length === 0) {
    return (
      <div>
        <PageHeader title="Compare timelines" description="Compare outcomes, divergence points, and entity state across branches." />
        <EmptyState
          title="No universes to compare"
          description="Create a universe and advance at least one timeline past tick zero to start comparing alternative histories."
          action={
            <Link to="/universes/new" className="mt-2">
              <Button>Create a universe</Button>
            </Link>
          }
        />
      </div>
    );
  }

  const selectedUniverse = universes.find((u) => u.id === universeId);

  return (
    <div className="space-y-5">
      <PageHeader
        eyebrow="Comparison workspace"
        title="Compare timelines"
        description="Inspect absolute and percentage differences, historical trends, divergence ticks, executed events, and side-by-side faction state."
      />

      <Card className="space-y-4">
        <div className="grid gap-4 md:grid-cols-[minmax(0,1fr)_180px_auto] md:items-end">
          <Select
            label="Universe"
            value={universeId}
            onChange={(e) => {
              setUniverseId(e.target.value);
              setSelectedIds([]);
              setResult(null);
              setError(null);
              setSearchParams({ universe: e.target.value }, { replace: true });
            }}
          >
            {universes.map((u) => (
              <option key={u.id} value={u.id}>
                {u.name}
              </option>
            ))}
          </Select>
          <Input
            label="Compare tick (optional)"
            type="number"
            min={0}
            placeholder="earliest current tick"
            value={tickInput}
            onChange={(e) => setTickInput(e.target.value)}
          />
          <Button onClick={() => void runCompare(selectedIds, universeId)} loading={comparing} disabled={selectedIds.length < 2}>
            Compare {selectedIds.length > 0 ? `(${selectedIds.length})` : ''}
          </Button>
        </div>

        <div>
          <div className="mb-2 flex items-center justify-between">
            <span className="text-sm font-medium text-slate-700 dark:text-slate-300">Select timelines (2–8)</span>
            {selectedUniverse && (
              <span className="text-xs text-slate-400">
                {selectedUniverse.name} · updated {formatDate(selectedUniverse.updated_at)}
              </span>
            )}
          </div>
          {timelinesLoading ? (
            <LoadingState label="Loading timelines…" />
          ) : timelines.length === 0 ? (
            <p className="text-sm text-slate-500 dark:text-slate-400">This universe has no timelines.</p>
          ) : (
            <div className="grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
              {timelines.map((t) => {
                const checked = selectedIds.includes(t.id);
                return (
                  <label
                    key={t.id}
                    className={`flex cursor-pointer items-start gap-2 rounded-lg border p-3 text-sm transition ${
                      checked ? 'border-brand-400 bg-brand-50/60 dark:border-brand-500 dark:bg-brand-950/40' : 'hover:bg-slate-50 dark:hover:bg-slate-800/50'
                    }`}
                  >
                    <input
                      type="checkbox"
                      className="mt-1 h-4 w-4 rounded border-slate-300 text-brand-600 focus:ring-brand-500 dark:border-slate-600 dark:bg-slate-900"
                      checked={checked}
                      onChange={(e) => {
                        setResult(null);
                        setSelectedIds((prev) =>
                          e.target.checked
                            ? prev.length >= 8
                              ? prev
                              : [...prev, t.id]
                            : prev.filter((id) => id !== t.id),
                        );
                      }}
                    />
                    <span className="min-w-0">
                      <span className="flex flex-wrap items-center gap-1.5">
                        <span className="truncate font-medium">{t.name}</span>
                        <Badge tone="info">tick {t.current_tick}</Badge>
                        {t.parent_timeline_id === null && <Badge>root</Badge>}
                      </span>
                      <span className="mt-0.5 block text-xs text-slate-500 dark:text-slate-400">
                        {t.parent_timeline_id ? `fork @ tick ${t.fork_tick}` : 'starts at tick 0'}
                      </span>
                    </span>
                  </label>
                );
              })}
            </div>
          )}
          <div className="mt-3 flex items-center justify-between gap-2">
            <button
              type="button"
              className="text-xs font-medium text-brand-600 hover:underline dark:text-brand-400"
              onClick={() => setSelectedIds(selectedIds.length === timelines.length ? [] : timelines.map((t) => t.id))}
              disabled={timelines.length === 0}
            >
              {selectedIds.length === timelines.length && timelines.length > 0 ? 'Clear selection' : 'Select all timelines'}
            </button>
            {timelines.length < 2 && (
              <span className="text-xs text-amber-600 dark:text-amber-400">
                Fork a timeline from the universe page to compare alternative histories.
              </span>
            )}
          </div>
        </div>
        <InlineError message={error} />
      </Card>

      {!result && !comparing && (
        <EmptyState
          title="Choose timelines to compare"
          description="Pick two or more timelines from the same universe. Comparisons align history at the earliest current tick (or a tick you specify) and show current-state differences as well."
        />
      )}
      {comparing && <LoadingState label="Computing comparison…" />}
      {result && <ComparisonView result={result} />}
    </div>
  );
}

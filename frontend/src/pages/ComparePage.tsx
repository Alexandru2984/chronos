import { useCallback, useEffect, useState } from 'react';
import { Link, useLocation } from 'react-router-dom';
import { api } from '../api/client';
import { MetricsChart } from '../components/MetricsChart';
import { Alert, Field, Loading, PageHeader, Panel } from '../components/ui';
import type { ComparisonResult, Universe } from '../types';

export function ComparePage() {
  const location = useLocation();
  const preselected = (location.state as { selected?: string[] } | null)?.selected ?? [];
  const [universes, setUniverses] = useState<Universe[]>([]);
  const [selected, setSelected] = useState<string[]>(preselected);
  const [result, setResult] = useState<ComparisonResult | null>(null);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    void api.listUniverses(false)
      .then((res) => setUniverses(res.universes))
      .catch((e) => setError(e instanceof Error ? e.message : 'Could not load timelines'))
      .finally(() => setLoading(false));
  }, []);

  const allTimelines = universes.flatMap((u) =>
    u.timelines.map((t) => ({ id: t.id, label: `${u.name} / ${t.name} (tick ${t.current_tick})` })),
  );

  const runCompare = useCallback(async (ids: string[]) => {
    if (ids.length < 2) {
      setError('Select at least two timelines to compare.');
      return;
    }
    setBusy(true);
    setError('');
    try {
      const res = await api.compare(ids);
      setResult(res);
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Comparison failed');
    } finally {
      setBusy(false);
    }
  }, []);

  const toggle = (id: string) => {
    const next = selected.includes(id) ? selected.filter((x) => x !== id) : [...selected, id];
    setSelected(next);
    setError('');
  };

  if (loading) return <Loading label="Loading comparisons…" />;

  return (
    <div>
      <PageHeader title="Compare timelines" subtitle="Inspect divergences, metric deltas and alternative outcomes." />
      {error && <div className="mb-4"><Alert kind="error">{error}</Alert></div>}
      <Panel className="mb-5 space-y-4">
        <Field label="Select 2–8 timelines (first selected is the baseline)" htmlFor="compare-select">
          <select
            id="compare-select"
            className="ch-select"
            value=""
            onChange={(e) => {
              if (e.target.value) toggle(e.target.value);
            }}
          >
            <option value="">Add a timeline…</option>
            {allTimelines.filter((t) => !selected.includes(t.id)).map((t) => (
              <option key={t.id} value={t.id}>{t.label}</option>
            ))}
          </select>
        </Field>
        <div className="flex flex-wrap gap-2">
          {selected.map((id, i) => {
            const t = allTimelines.find((x) => x.id === id);
            return (
              <span key={id} className="ch-tag">
                {i === 0 ? 'BASE · ' : ''}{t?.label ?? id.slice(0, 8)}
                <button className="ml-2 border-0 bg-transparent cursor-pointer" aria-label="Remove timeline" onClick={() => toggle(id)}>×</button>
              </span>
            );
          })}
        </div>
        <button className="ch-btn ch-btn-primary" onClick={() => void runCompare(selected)} disabled={busy || selected.length < 2}>
          {busy ? 'Comparing…' : 'Compare selected'}
        </button>
      </Panel>

      {result && (
        <div className="space-y-5">
          <Panel>
            <h2 className="text-lg font-bold mb-3">Historical series</h2>
            <MetricsChart
              series={result.series}
              timelineNames={Object.fromEntries(result.timelines.map((t) => [t.id, t.name]))}
            />
          </Panel>
          {result.pairs.map((pair) => (
            <Panel key={pair.other_timeline_id} className="space-y-4">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <h2 className="text-lg font-bold">Baseline vs {result.timelines.find((t) => t.id === pair.other_timeline_id)?.name}</h2>
                <span className="ch-tag">
                  {pair.divergence_tick === null ? 'No divergence yet' : `First divergence at tick ${pair.divergence_tick}`}
                </span>
              </div>
              <p className="text-xs" style={{ color: 'var(--muted)' }}>Compared at aligned tick {pair.compared_tick}</p>
              <div className="overflow-x-auto">
                <table className="w-full text-sm">
                  <thead>
                    <tr className="text-left text-xs uppercase" style={{ color: 'var(--muted)' }}>
                      <th className="p-2">Faction</th><th>Metric</th><th>Baseline</th><th>Other</th><th>Absolute Δ</th><th>Percentage Δ</th>
                    </tr>
                  </thead>
                  <tbody>
                    {pair.metrics.map((m) => (
                      <tr key={`${m.faction_id}-${m.metric}`} className="border-t" style={{ borderColor: 'var(--border)' }}>
                        <td className="p-2 font-semibold">{m.faction_name}</td>
                        <td>{m.metric}</td>
                        <td className="ch-mono">{m.base}</td>
                        <td className="ch-mono">{m.other}</td>
                        <td className="ch-mono" style={{ color: m.absolute > 0 ? 'var(--accent-text)' : m.absolute < 0 ? 'var(--danger)' : undefined }}>
                          {m.absolute > 0 ? '+' : ''}{m.absolute}
                        </td>
                        <td className="ch-mono">{m.percent === null ? '—' : `${m.percent.toFixed(2)}%`}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
              {pair.events.length > 0 && (
                <div>
                  <h3 className="font-semibold mb-2">Event differences</h3>
                  <div className="flex flex-wrap gap-2">
                    {pair.events.map((ev) => (
                      <span key={ev.event_id} className="ch-tag">
                        {ev.event_name}: base {ev.base_tick ?? '—'} / other {ev.other_tick ?? '—'}
                      </span>
                    ))}
                  </div>
                </div>
              )}
            </Panel>
          ))}
          <Panel>
            <h2 className="text-lg font-bold mb-3">Side-by-side timeline state</h2>
            <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
              {result.timelines.map((tl) => {
                const snap = tl.snapshots[tl.snapshots.length - 1];
                return (
                  <div key={tl.id} className="rounded-lg border p-3" style={{ borderColor: 'var(--border)' }}>
                    <div className="flex justify-between items-center mb-2">
                      <Link to={`/timelines/${tl.id}`} className="font-bold no-underline" style={{ color: 'var(--accent-text)' }}>{tl.name}</Link>
                      <span className="ch-tag">Tick {tl.current_tick}</span>
                    </div>
                    {snap ? (
                      <table className="w-full text-xs">
                        <thead><tr style={{ color: 'var(--muted)' }}><th className="text-left">Faction</th><th>Pop</th><th>Food</th><th>Energy</th><th>Stab</th></tr></thead>
                        <tbody>
                          {snap.state.factions.map((f) => (
                            <tr key={f.id} className="border-t" style={{ borderColor: 'var(--border)' }}>
                              <td className="p-1 truncate">{f.name}</td><td className="ch-mono">{f.population}</td><td className="ch-mono">{f.food}</td>
                              <td className="ch-mono">{f.energy}</td><td className="ch-mono">{f.stability}</td>
                            </tr>
                          ))}
                        </tbody>
                      </table>
                    ) : <p className="text-xs" style={{ color: 'var(--muted)' }}>No snapshots</p>}
                  </div>
                );
              })}
            </div>
          </Panel>
        </div>
      )}
    </div>
  );
}

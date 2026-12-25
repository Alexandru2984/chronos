import { useState } from 'react';
import { api, ApiError } from '../../api/client';
import type { RelationshipConfig, Universe } from '../../api/types';
import { FactionListEditor } from '../../components/FactionListEditor';
import { ErrorState } from '../../components/ui';

function relationshipStatus(score: number): string {
  if (score <= -34) return 'hostile';
  if (score >= 34) return 'cooperative';
  return 'neutral';
}

export function FactionsTab({
  universe,
  readOnly,
  onChanged,
}: {
  universe: Universe;
  readOnly: boolean;
  onChanged: (u: Universe) => void;
}) {
  const [factions, setFactions] = useState(universe.config.factions);
  const [relationships, setRelationships] = useState(universe.config.relationships);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [busy, setBusy] = useState(false);

  const updateRelationship = (index: number, patch: Partial<RelationshipConfig>) => {
    setRelationships(relationships.map((r, i) => (i === index ? { ...r, ...patch } : r)));
  };

  const save = async () => {
    setError('');
    setNotice('');
    const ids = factions.map((f) => f.id);
    if (new Set(ids).size !== ids.length || ids.some((id) => !id)) {
      setError('Faction identifiers must be non-empty and unique.');
      return;
    }
    for (const rel of relationships) {
      if (!ids.includes(rel.source_faction_id) || !ids.includes(rel.target_faction_id)) {
        setError('Every relationship must reference an existing faction.');
        return;
      }
      if (rel.score < -100 || rel.score > 100) {
        setError('Relationship scores must be between -100 and 100.');
        return;
      }
    }
    setBusy(true);
    try {
      const config = { ...universe.config, factions, relationships };
      const res = await api.patchUniverse(universe.id, { config });
      onChanged(res.universe);
      setNotice('Factions and relationships saved.');
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Save failed');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="flex flex-col gap-5">
      <section className="card flex flex-col gap-3">
        <h2 className="text-base font-semibold text-slate-900 dark:text-white">Factions</h2>
        <FactionListEditor factions={factions} onChange={setFactions} />
      </section>

      <section className="card flex flex-col gap-3">
        <div className="flex items-center justify-between">
          <h2 className="text-base font-semibold text-slate-900 dark:text-white">Diplomatic relationships</h2>
          {!readOnly ? (
            <button
              className="btn-secondary px-3 py-1.5 text-xs"
              onClick={() =>
                setRelationships([
                  ...relationships,
                  {
                    id: `rel_${Date.now().toString(36)}`,
                    source_faction_id: factions[0]?.id ?? '',
                    target_faction_id: factions[1]?.id ?? '',
                    score: 0,
                  },
                ])
              }
            >
              + Add relationship
            </button>
          ) : null}
        </div>
        {relationships.length === 0 ? (
          <p className="text-sm text-slate-500 dark:text-slate-400">No diplomatic relationships configured.</p>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full min-w-[560px] border-collapse">
              <thead>
                <tr className="border-b border-slate-200 dark:border-ink-800">
                  <th className="th">Source</th>
                  <th className="th">Target</th>
                  <th className="th">Score</th>
                  <th className="th">Status</th>
                  {!readOnly ? <th className="th" /> : null}
                </tr>
              </thead>
              <tbody>
                {relationships.map((rel, index) => (
                  <tr key={index} className="border-b border-slate-100 dark:border-ink-800/60">
                    <td className="td">
                      <select
                        aria-label={`Relationship ${index + 1} source faction`}
                        className="input"
                        value={rel.source_faction_id}
                        disabled={readOnly}
                        onChange={(e) => updateRelationship(index, { source_faction_id: e.target.value })}
                      >
                        {factions.map((f) => <option key={f.id} value={f.id}>{f.name || f.id}</option>)}
                      </select>
                    </td>
                    <td className="td">
                      <select
                        aria-label={`Relationship ${index + 1} target faction`}
                        className="input"
                        value={rel.target_faction_id}
                        disabled={readOnly}
                        onChange={(e) => updateRelationship(index, { target_faction_id: e.target.value })}
                      >
                        {factions.map((f) => <option key={f.id} value={f.id}>{f.name || f.id}</option>)}
                      </select>
                    </td>
                    <td className="td">
                      <input
                        type="number"
                        aria-label={`Relationship ${index + 1} score`}
                        className="input w-24 font-mono"
                        min={-100}
                        max={100}
                        value={rel.score}
                        disabled={readOnly}
                        onChange={(e) => updateRelationship(index, { score: Math.max(-100, Math.min(100, Number(e.target.value))) })}
                      />
                    </td>
                    <td className="td text-sm capitalize">{relationshipStatus(rel.score)}</td>
                    {!readOnly ? (
                      <td className="td text-right">
                        <button className="btn-ghost px-2 py-1 text-xs text-rose-600 dark:text-rose-400" onClick={() => setRelationships(relationships.filter((_, i) => i !== index))}>
                          Remove
                        </button>
                      </td>
                    ) : null}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>

      {error ? <ErrorState message={error} /> : null}
      {notice ? <p className="text-sm text-emerald-600 dark:text-emerald-400">{notice}</p> : null}
      {!readOnly ? (
        <div className="flex justify-end">
          <button className="btn-primary" onClick={() => void save()} disabled={busy}>
            {busy ? 'Saving…' : 'Save entities'}
          </button>
        </div>
      ) : null}
    </div>
  );
}

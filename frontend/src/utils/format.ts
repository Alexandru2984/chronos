import type { RelationshipStatus } from '../types/chronos';

export function formatInt(n: number | undefined | null): string {
  if (n === undefined || n === null || Number.isNaN(n)) return '0';
  return new Intl.NumberFormat('en-US').format(Math.trunc(n));
}

export function formatSignedDiff(diff: number): string {
  if (diff > 0) return `+${formatInt(diff)}`;
  return formatInt(diff);
}

export function formatPercentDiff(pct: number | null | undefined): string {
  if (pct === null || pct === undefined || Number.isNaN(pct) || !Number.isFinite(pct)) {
    return 'N/A';
  }
  const sign = pct > 0 ? '+' : '';
  return `${sign}${pct.toFixed(2)}%`;
}

export function slugifyKey(input: string): string {
  const cleaned = input
    .toLowerCase()
    .trim()
    .replace(/[^a-z0-9_-]+/g, '-')
    .replace(/^[^a-z0-9]+/, '')
    .slice(0, 48);
  return cleaned || 'entity-1';
}

export function deriveRelationshipStatus(score: number): RelationshipStatus {
  if (score >= 60) return 'allied';
  if (score >= 20) return 'cooperative';
  if (score > -20) return 'neutral';
  if (score > -60) return 'tense';
  return 'hostile';
}

export function statusBadgeClass(status: string): string {
  switch (status) {
    case 'allied':
      return 'bg-emerald-500/15 text-emerald-700 dark:text-emerald-300 border-emerald-500/30';
    case 'cooperative':
      return 'bg-sky-500/15 text-sky-700 dark:text-sky-300 border-sky-500/30';
    case 'neutral':
      return 'bg-slate-500/15 text-slate-700 dark:text-slate-300 border-slate-500/30';
    case 'tense':
      return 'bg-amber-500/15 text-amber-700 dark:text-amber-300 border-amber-500/30';
    case 'hostile':
      return 'bg-rose-500/15 text-rose-700 dark:text-rose-300 border-rose-500/30';
    default:
      return 'bg-slate-500/15 text-slate-700 dark:text-slate-300 border-slate-500/30';
  }
}

export function shortHash(hash: string | undefined): string {
  if (!hash) return '—';
  return hash.slice(0, 12);
}

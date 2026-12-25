import type { ReactNode } from 'react';
import { Brand, ThemeToggle } from '../components/Layout';

export function AuthShell({
  title,
  subtitle,
  children,
  footer,
}: {
  title: string;
  subtitle: string;
  children: ReactNode;
  footer: ReactNode;
}) {
  return (
    <div className="relative flex min-h-screen flex-col overflow-hidden bg-slate-100 text-slate-900 dark:bg-slate-950 dark:text-slate-100">
      <div className="pointer-events-none absolute inset-0 bg-[radial-gradient(circle_at_20%_20%,rgba(99,102,241,0.22),transparent_45%),radial-gradient(circle_at_80%_0%,rgba(139,92,246,0.18),transparent_40%),radial-gradient(circle_at_50%_100%,rgba(14,165,233,0.14),transparent_50%)] dark:bg-[radial-gradient(circle_at_20%_20%,rgba(99,102,241,0.28),transparent_45%),radial-gradient(circle_at_80%_0%,rgba(139,92,246,0.22),transparent_40%),radial-gradient(circle_at_50%_100%,rgba(14,165,233,0.16),transparent_50%)]" />
      <div className="relative z-10 flex items-center justify-between px-4 py-4 sm:px-8">
        <Brand />
        <ThemeToggle />
      </div>
      <div className="relative z-10 flex flex-1 items-center justify-center px-4 py-8">
        <div className="w-full max-w-md">
          <div className="rounded-2xl border bg-white/95 p-6 text-slate-900 shadow-2xl backdrop-blur dark:border-white/10 dark:bg-slate-900/95 dark:text-slate-100 sm:p-8">
            <h1 className="text-2xl font-bold tracking-tight">{title}</h1>
            <p className="mt-1 text-sm text-slate-500 dark:text-slate-400">{subtitle}</p>
            <div className="mt-6">{children}</div>
            <div className="mt-6 border-t pt-4 text-center text-sm text-slate-500 dark:text-slate-400">{footer}</div>
          </div>
          <p className="mt-4 text-center text-xs text-slate-500 dark:text-slate-400">
            Deterministic simulation · Branching timelines · Historical replay
          </p>
        </div>
      </div>
    </div>
  );
}

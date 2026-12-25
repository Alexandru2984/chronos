import { useCallback, useEffect, useState } from 'react';
import { useParams, useSearchParams } from 'react-router-dom';
import { api, ApiError } from '../api/client';
import type { Timeline, Universe } from '../api/types';
import { Badge, ErrorState, Spinner, Tabs } from '../components/ui';
import { OverviewTab } from './tabs/OverviewTab';
import { FactionsTab } from './tabs/FactionsTab';
import { RulesTab } from './tabs/RulesTab';
import { EventsTab } from './tabs/EventsTab';
import { TimelinesTab } from './tabs/TimelinesTab';
import { CompareTab } from './tabs/CompareTab';
import { SettingsTab } from './tabs/SettingsTab';

const tabKeys = ['overview', 'factions', 'rules', 'events', 'timelines', 'compare', 'settings'] as const;

export function UniverseDetailPage() {
  const { id = '' } = useParams();
  const [searchParams, setSearchParams] = useSearchParams();
  const tabParam = searchParams.get('tab') ?? 'overview';
  const activeTab = (tabKeys as readonly string[]).includes(tabParam) ? tabParam : 'overview';

  const [universe, setUniverse] = useState<Universe | null>(null);
  const [timelines, setTimelines] = useState<Timeline[]>([]);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(true);

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const [u, tls] = await Promise.all([api.getUniverse(id), api.listTimelines(id)]);
      setUniverse(u.universe);
      setTimelines(tls.timelines);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to load universe');
      setUniverse(null);
    } finally {
      setLoading(false);
    }
  }, [id]);

  useEffect(() => {
    void load();
  }, [load]);

  const changeTab = (key: string) => {
    setSearchParams({ tab: key }, { replace: true });
  };

  if (loading && !universe) return <Spinner label="Loading universe" />;
  if (error && !universe) return <ErrorState message={error} onRetry={() => void load()} />;
  if (!universe) return null;

  const readOnly = universe.access === 'read';

  return (
    <div className="flex flex-col gap-5">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <div className="flex flex-wrap items-center gap-2">
            <h1 className="text-xl font-semibold text-slate-900 dark:text-white">{universe.name}</h1>
            <Badge tone={universe.status === 'active' ? 'green' : 'amber'}>{universe.status}</Badge>
            {readOnly ? <Badge tone="blue">read-only</Badge> : null}
          </div>
          {universe.description ? <p className="mt-1 max-w-3xl text-sm text-slate-500 dark:text-slate-400">{universe.description}</p> : null}
          <p className="mt-1 text-xs text-slate-500 dark:text-slate-400">Seed <span className="font-mono">{universe.seed}</span> · schema v{universe.schema_version}</p>
        </div>
      </div>

      <Tabs
        active={activeTab}
        onChange={changeTab}
        tabs={[
          { key: 'overview', label: 'Overview' },
          { key: 'factions', label: 'Factions' },
          { key: 'rules', label: 'Rules' },
          { key: 'events', label: 'Events', count: undefined },
          { key: 'timelines', label: 'Timelines', count: timelines.length },
          { key: 'compare', label: 'Compare' },
          { key: 'settings', label: 'Settings' },
        ]}
      />

      {activeTab === 'overview' ? (
        <OverviewTab universe={universe} readOnly={readOnly} onChanged={(u) => setUniverse(u)} />
      ) : null}
      {activeTab === 'factions' ? (
        <FactionsTab universe={universe} readOnly={readOnly} onChanged={(u) => setUniverse(u)} />
      ) : null}
      {activeTab === 'rules' ? (
        <RulesTab universe={universe} readOnly={readOnly} onChanged={(u) => setUniverse(u)} />
      ) : null}
      {activeTab === 'events' ? <EventsTab universe={universe} timelines={timelines} readOnly={readOnly} /> : null}
      {activeTab === 'timelines' ? (
        <TimelinesTab
          universe={universe}
          timelines={timelines}
          readOnly={readOnly}
          onChanged={() => void load()}
        />
      ) : null}
      {activeTab === 'compare' ? <CompareTab timelines={timelines} /> : null}
      {activeTab === 'settings' ? (
        <SettingsTab universe={universe} readOnly={readOnly} onChanged={(u) => setUniverse(u)} />
      ) : null}
    </div>
  );
}

import { lazy, Suspense, useState } from 'react';
import { BrowserRouter, Link, Navigate, NavLink, Outlet, Route, Routes, useLocation } from 'react-router-dom';
import { AuthProvider, useAuth } from './auth';
import { Button, ErrorBanner, Loading } from './components/ui';
import { AuthPage } from './pages/AuthPage';
import { DashboardPage } from './pages/DashboardPage';
import { useTheme } from './theme';

// Pages with charts, graphs or large editors are loaded on demand.
const WizardPage = lazy(() => import('./pages/WizardPage'));
const UniversePage = lazy(() => import('./pages/UniversePage'));
const UniverseEditorPage = lazy(() => import('./pages/UniverseEditorPage'));
const TimelinePage = lazy(() => import('./pages/TimelinePage'));
const ComparePage = lazy(() => import('./pages/ComparePage'));
const SettingsPage = lazy(() => import('./pages/SettingsPage'));

function Shell() {
  const { user, logout } = useAuth();
  const { dark, set } = useTheme();
  const [error, setError] = useState<unknown>();
  const location = useLocation();
  const link = ({ isActive }: { isActive: boolean }) =>
    `rounded-md px-2.5 py-1.5 text-sm font-medium ${isActive ? 'bg-accent-soft' : 'text-muted hover:text-ink'}`;
  return (
    <div className="min-h-dvh">
      <a href="#main" className="sr-only focus:not-sr-only focus:absolute focus:left-2 focus:top-2 focus:z-50 focus:rounded-md focus:bg-surface focus:p-2">
        Skip to content
      </a>
      <header className="border-b border-line bg-surface">
        <nav aria-label="Main" className="mx-auto flex max-w-6xl flex-wrap items-center gap-2 px-4 py-2.5">
          <Link to="/" className="mr-2 flex items-center gap-2 font-semibold">
            <img src="/favicon.svg" alt="" className="size-6" />
            Chronos
          </Link>
          <NavLink to="/" end className={link}>
            Universes
          </NavLink>
          <NavLink to="/settings" className={link}>
            Settings
          </NavLink>
          <div className="ml-auto flex items-center gap-2">
            <span className="hidden max-w-48 truncate text-sm text-muted sm:inline">{user?.displayName}</span>
            <Button variant="ghost" small onClick={() => set(dark ? 'light' : 'dark')} aria-label={`Switch to ${dark ? 'light' : 'dark'} theme`}>
              {dark ? '☀ Light' : '☾ Dark'}
            </Button>
            <Button small onClick={() => logout().catch(setError)}>
              Sign out
            </Button>
          </div>
        </nav>
      </header>
      <main id="main" className="mx-auto max-w-6xl px-4 py-6">
        <ErrorBanner error={error} />
        <Suspense fallback={<Loading />}>
          <Outlet key={location.pathname} />
        </Suspense>
      </main>
    </div>
  );
}

function Protected() {
  const { user, loading, error } = useAuth();
  const location = useLocation();
  if (loading) return <Loading label="Checking your session…" />;
  if (error) {
    return (
      <div className="mx-auto max-w-md p-6">
        <ErrorBanner error={error} onRetry={() => window.location.reload()} />
      </div>
    );
  }
  if (!user) return <Navigate to="/login" replace state={{ from: location.pathname + location.search }} />;
  return <Shell />;
}

export function AppRoutes() {
  return (
    <Routes>
      <Route path="/login" element={<AuthPage mode="login" />} />
      <Route path="/register" element={<AuthPage mode="register" />} />
      <Route element={<Protected />}>
        <Route index element={<DashboardPage />} />
        <Route path="universes/new" element={<WizardPage />} />
        <Route path="universes/:id" element={<UniversePage />} />
        <Route path="universes/:id/edit" element={<UniverseEditorPage />} />
        <Route path="universes/:id/compare" element={<ComparePage />} />
        <Route path="timelines/:id" element={<TimelinePage />} />
        <Route path="settings" element={<SettingsPage />} />
        <Route
          path="*"
          element={
            <p>
              This page does not exist. <Link className="underline" to="/">Back to your universes</Link>
            </p>
          }
        />
      </Route>
    </Routes>
  );
}

export function App() {
  return (
    <AuthProvider>
      <BrowserRouter>
        <AppRoutes />
      </BrowserRouter>
    </AuthProvider>
  );
}

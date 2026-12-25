import { NavLink, Outlet, useNavigate } from 'react-router-dom';
import { useAuth } from '../context/AuthContext';
import { useTheme } from '../context/ThemeContext';

export function Layout() {
  const { user, logout } = useAuth();
  const { theme, toggle } = useTheme();
  const navigate = useNavigate();

  return (
    <div className="flex min-h-full flex-col">
      <header className="sticky top-0 z-30 border-b border-slate-200 bg-white/95 backdrop-blur dark:border-ink-800 dark:bg-ink-950/95">
        <div className="mx-auto flex max-w-7xl flex-wrap items-center gap-3 px-4 py-3">
          <NavLink to="/" className="flex items-center gap-2 text-base font-semibold text-slate-900 dark:text-white">
            <span className="inline-flex h-7 w-7 items-center justify-center rounded-lg bg-accent-600 text-sm text-white">∞</span>
            Chronos
          </NavLink>
          <nav className="flex flex-1 flex-wrap items-center gap-1 text-sm">
            <NavLink
              to="/"
              className={({ isActive }) =>
                `rounded-md px-3 py-1.5 ${isActive ? 'bg-slate-100 font-medium text-slate-900 dark:bg-ink-800 dark:text-white' : 'text-slate-600 hover:text-slate-900 dark:text-slate-300 dark:hover:text-white'}`
              }
              end
            >
              Universes
            </NavLink>
            <NavLink
              to="/settings"
              className={({ isActive }) =>
                `rounded-md px-3 py-1.5 ${isActive ? 'bg-slate-100 font-medium text-slate-900 dark:bg-ink-800 dark:text-white' : 'text-slate-600 hover:text-slate-900 dark:text-slate-300 dark:hover:text-white'}`
              }
            >
              Settings
            </NavLink>
          </nav>
          <div className="flex items-center gap-2">
            <button className="btn-ghost px-2.5" onClick={toggle} aria-label="Toggle color theme" title="Toggle theme">
              {theme === 'dark' ? '☀' : '☾'}
            </button>
            {user ? (
              <>
                <span className="hidden text-sm text-slate-600 dark:text-slate-300 sm:inline">{user.display_name || user.username}</span>
                <button
                  className="btn-secondary"
                  onClick={async () => {
                    await logout();
                    navigate('/login');
                  }}
                >
                  Log out
                </button>
              </>
            ) : null}
          </div>
        </div>
      </header>
      <main className="mx-auto w-full max-w-7xl flex-1 px-4 py-6">
        <Outlet />
      </main>
      <footer className="border-t border-slate-200 py-4 text-center text-xs text-slate-500 dark:border-ink-800 dark:text-slate-500">
        Chronos — deterministic branching universe simulation
      </footer>
    </div>
  );
}

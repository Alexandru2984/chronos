import { NavLink, Outlet, useNavigate } from 'react-router-dom';
import { useAuth } from '../context/AuthContext';
import { useTheme } from '../context/ThemeContext';

const links = [
  { to: '/', label: 'Universes', end: true },
  { to: '/compare', label: 'Compare' },
  { to: '/settings', label: 'Settings' },
];

export function Layout() {
  const { user, logout } = useAuth();
  const { theme, toggle } = useTheme();
  const navigate = useNavigate();

  const handleLogout = async () => {
    await logout();
    navigate('/login');
  };

  return (
    <div className="min-h-screen flex flex-col lg:flex-row">
      <aside className="lg:w-60 shrink-0 border-b lg:border-b-0 lg:border-r" style={{ borderColor: 'var(--border)', background: 'var(--surface)' }}>
        <div className="flex items-center justify-between px-4 py-3 lg:py-5">
          <NavLink to="/" className="flex items-center gap-2 no-underline" style={{ color: 'var(--text)' }}>
            <span className="inline-flex h-8 w-8 items-center justify-center rounded-lg font-black text-sm" style={{ background: 'var(--accent)', color: '#042f2e' }}>C</span>
            <span className="text-lg font-extrabold tracking-tight">CHRONOS</span>
          </NavLink>
          <button className="ch-btn px-2 py-1 text-xs" onClick={toggle} aria-label="Toggle color theme">
            {theme === 'dark' ? 'Light' : 'Dark'}
          </button>
        </div>
        <nav aria-label="Main navigation" className="flex lg:flex-col gap-1 px-3 pb-3 lg:pb-0">
          {links.map((link) => (
            <NavLink
              key={link.to}
              to={link.to}
              end={link.end}
              className="px-3 py-2 rounded-lg text-sm font-semibold no-underline"
              style={({ isActive }) => ({
                background: isActive ? 'var(--accent-soft)' : 'transparent',
                color: isActive ? 'var(--accent-text)' : 'var(--muted)',
              })}
            >
              {link.label}
            </NavLink>
          ))}
        </nav>
        <div className="hidden lg:block mt-auto p-4 border-t" style={{ borderColor: 'var(--border)' }}>
          <div className="text-xs font-semibold truncate">{user?.display_name}</div>
          <div className="text-xs truncate mb-3" style={{ color: 'var(--muted)' }}>{user?.email}</div>
          <button className="ch-btn w-full text-xs" onClick={handleLogout}>Sign out</button>
        </div>
      </aside>
      <main className="flex-1 min-w-0 p-4 sm:p-6 lg:p-8 max-w-[1400px] w-full mx-auto">
        <Outlet />
      </main>
    </div>
  );
}

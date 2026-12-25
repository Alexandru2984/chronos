import { Link, NavLink, useNavigate } from 'react-router-dom';
import { useAuth } from '../context/AuthContext';
import { useEffect, useState } from 'react';

export function Layout({ children }: { children: React.ReactNode }) {
  const { user, logout } = useAuth();
  const nav = useNavigate();
  const [dark, setDark] = useState(() => localStorage.getItem('chronos_theme') === 'dark');
  useEffect(() => {
    document.documentElement.classList.toggle('dark', dark);
    localStorage.setItem('chronos_theme', dark ? 'dark' : 'light');
  }, [dark]);
  return (
    <div className="min-h-screen">
      <header className="border-b border-slate-200 dark:border-slate-800 bg-white/80 dark:bg-slate-900/80 backdrop-blur sticky top-0 z-20">
        <div className="max-w-7xl mx-auto px-4 py-3 flex items-center gap-4">
          <Link to="/" className="font-bold text-xl tracking-tight text-brand-700 dark:text-brand-400">Chronos</Link>
          {user && (
            <nav className="flex items-center gap-3 text-sm">
              <NavLink to="/" className={({isActive})=>isActive?"text-brand-600 font-medium":"text-slate-600 dark:text-slate-300 hover:text-slate-900"}>Universes</NavLink>
              <NavLink to="/settings" className={({isActive})=>isActive?"text-brand-600 font-medium":"text-slate-600 dark:text-slate-300 hover:text-slate-900"}>Settings</NavLink>
            </nav>
          )}
          <div className="ml-auto flex items-center gap-3">
            <button className="btn-secondary" onClick={()=>setDark(d=>!d)} aria-label="Toggle theme">{dark ? 'Light' : 'Dark'}</button>
            {user ? (
              <>
                <span className="text-sm text-slate-600 dark:text-slate-300 hidden sm:inline">{user.display_name}</span>
                <button className="btn-secondary" onClick={async()=>{ await logout(); nav('/login'); }}>Logout</button>
              </>
            ) : (
              <>
                <Link to="/login" className="btn-secondary">Login</Link>
                <Link to="/register" className="btn-primary">Sign up</Link>
              </>
            )}
          </div>
        </div>
      </header>
      <main className="max-w-7xl mx-auto px-4 py-6">{children}</main>
    </div>
  );
}

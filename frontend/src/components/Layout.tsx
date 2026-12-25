import { Link, NavLink, Outlet, useNavigate } from 'react-router-dom'
import { useAuth } from '../lib/auth'
import { useEffect, useState } from 'react'

export default function Layout() {
  const { user, logout } = useAuth()
  const nav = useNavigate()
  const [dark, setDark] = useState(() => localStorage.getItem('chronos_theme') === 'dark')
  useEffect(() => {
    document.documentElement.classList.toggle('dark', dark)
    localStorage.setItem('chronos_theme', dark ? 'dark' : 'light')
  }, [dark])
  return (
    <div className="min-h-screen bg-sand dark:bg-gray-950 text-gray-900 dark:text-gray-100">
      <header className="border-b border-gray-200 dark:border-gray-800 bg-white/80 dark:bg-gray-900/80 backdrop-blur sticky top-0 z-10">
        <div className="max-w-7xl mx-auto px-4 py-3 flex items-center justify-between gap-4">
          <div className="flex items-center gap-4">
            <Link to="/" className="font-bold text-xl tracking-tight text-accent">Chronos</Link>
            <nav className="hidden sm:flex items-center gap-3 text-sm">
              <NavLink to="/" className={({isActive})=> isActive? 'text-accent font-medium':'text-gray-600 dark:text-gray-300 hover:text-accent'}>Universes</NavLink>
              <NavLink to="/compare" className={({isActive})=> isActive? 'text-accent font-medium':'text-gray-600 dark:text-gray-300 hover:text-accent'}>Compare</NavLink>
              <NavLink to="/settings" className={({isActive})=> isActive? 'text-accent font-medium':'text-gray-600 dark:text-gray-300 hover:text-accent'}>Settings</NavLink>
            </nav>
          </div>
          <div className="flex items-center gap-3">
            <button className="btn-secondary" onClick={() => setDark(d => !d)} aria-label="Toggle theme">{dark ? 'Light' : 'Dark'}</button>
            <span className="text-sm text-gray-600 dark:text-gray-300 hidden md:inline">{user?.displayName}</span>
            <button className="btn-secondary" onClick={async () => { await logout(); nav('/login') }}>Logout</button>
          </div>
        </div>
      </header>
      <main className="max-w-7xl mx-auto px-4 py-6">
        <Outlet />
      </main>
    </div>
  )
}

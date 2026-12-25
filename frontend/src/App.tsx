import { BrowserRouter, Routes, Route, Navigate } from 'react-router-dom'
import { useState, useEffect } from 'react'
import { api, getToken, clearToken } from './api/client'
import Login from './pages/Login'
import Register from './pages/Register'
import Dashboard from './pages/Dashboard'
import UniverseView from './pages/UniverseView'
import CompareView from './pages/CompareView'

export default function App() {
  const [authed, setAuthed] = useState<boolean | null>(null)
  useEffect(() => {
    if (!getToken()) { setAuthed(false); return }
    api.me().then(() => setAuthed(true)).catch(() => { clearToken(); setAuthed(false) })
  }, [])
  if (authed === null) return <div className="p-8">Loading...</div>
  return (
    <BrowserRouter>
      <Routes>
        <Route path="/login" element={authed ? <Navigate to="/" /> : <Login onAuth={() => setAuthed(true)} />} />
        <Route path="/register" element={authed ? <Navigate to="/" /> : <Register onAuth={() => setAuthed(true)} />} />
        <Route path="/" element={authed ? <Dashboard /> : <Navigate to="/login" />} />
        <Route path="/universes/:id" element={authed ? <UniverseView /> : <Navigate to="/login" />} />
        <Route path="/compare" element={authed ? <CompareView /> : <Navigate to="/login" />} />
      </Routes>
    </BrowserRouter>
  )
}

import { FormEvent, useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { useAuth } from '../lib/auth'

export default function LoginPage() {
  const { login } = useAuth()
  const nav = useNavigate()
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(false)
  const onSubmit = async (e: FormEvent) => {
    e.preventDefault(); setError(''); setLoading(true)
    try { await login(email, password); nav('/') } catch (err: any) { setError(err.message || 'Login failed') } finally { setLoading(false) }
  }
  return (
    <div className="min-h-screen bg-sand dark:bg-gray-950 flex items-center justify-center p-4">
      <div className="card w-full max-w-md p-6">
        <h1 className="text-2xl font-bold text-accent mb-1">Chronos</h1>
        <p className="text-sm text-gray-600 dark:text-gray-400 mb-6">Sign in to simulate alternate histories.</p>
        <form onSubmit={onSubmit} className="space-y-4">
          <div><label className="label">Email</label><input className="input" type="email" value={email} onChange={e=>setEmail(e.target.value)} required /></div>
          <div><label className="label">Password</label><input className="input" type="password" value={password} onChange={e=>setPassword(e.target.value)} required /></div>
          {error && <div className="text-sm text-red-600">{error}</div>}
          <button className="btn-primary w-full" disabled={loading}>{loading ? 'Signing in...' : 'Sign in'}</button>
        </form>
        <p className="text-sm mt-4 text-gray-600 dark:text-gray-400">No account? <Link to="/register" className="text-accent underline">Register</Link></p>
      </div>
    </div>
  )
}

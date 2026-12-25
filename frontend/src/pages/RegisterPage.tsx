import { FormEvent, useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { useAuth } from '../lib/auth'

export default function RegisterPage() {
  const { register } = useAuth()
  const nav = useNavigate()
  const [displayName, setDisplayName] = useState('')
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(false)
  const onSubmit = async (e: FormEvent) => {
    e.preventDefault(); setError(''); setLoading(true)
    try { await register(email, password, displayName); nav('/') } catch (err: any) { setError(err.message || 'Registration failed') } finally { setLoading(false) }
  }
  return (
    <div className="min-h-screen bg-sand dark:bg-gray-950 flex items-center justify-center p-4">
      <div className="card w-full max-w-md p-6">
        <h1 className="text-2xl font-bold text-accent mb-1">Create account</h1>
        <p className="text-sm text-gray-600 dark:text-gray-400 mb-6">Build your own branching universes.</p>
        <form onSubmit={onSubmit} className="space-y-4">
          <div><label className="label">Display name</label><input className="input" value={displayName} onChange={e=>setDisplayName(e.target.value)} required /></div>
          <div><label className="label">Email</label><input className="input" type="email" value={email} onChange={e=>setEmail(e.target.value)} required /></div>
          <div><label className="label">Password</label><input className="input" type="password" value={password} onChange={e=>setPassword(e.target.value)} minLength={8} required /></div>
          {error && <div className="text-sm text-red-600">{error}</div>}
          <button className="btn-primary w-full" disabled={loading}>{loading ? 'Creating...' : 'Create account'}</button>
        </form>
        <p className="text-sm mt-4 text-gray-600 dark:text-gray-400">Already have an account? <Link to="/login" className="text-accent underline">Sign in</Link></p>
      </div>
    </div>
  )
}

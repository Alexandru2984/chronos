import { useState } from 'react'
import { api, setToken } from '../api/client'

export default function Login({ onAuth }: { onAuth: () => void }) {
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [err, setErr] = useState('')
  const submit = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      const r = await api.login({ email, password })
      setToken(r.token)
      onAuth()
    } catch (e: any) { setErr(e.message) }
  }
  return (
    <div className="min-h-screen flex items-center justify-center bg-gray-100 dark:bg-gray-900">
      <form onSubmit={submit} className="bg-white dark:bg-gray-800 p-8 rounded shadow w-96 space-y-4">
        <h1 className="text-2xl font-bold">Chronos Login</h1>
        <input className="w-full border p-2 rounded" placeholder="Email" value={email} onChange={e=>setEmail(e.target.value)} />
        <input className="w-full border p-2 rounded" type="password" placeholder="Password" value={password} onChange={e=>setPassword(e.target.value)} />
        {err && <div className="text-red-500 text-sm">{err}</div>}
        <button className="w-full bg-blue-600 text-white p-2 rounded">Login</button>
        <a href="/register" className="text-blue-600 text-sm">Register</a>
      </form>
    </div>
  )
}

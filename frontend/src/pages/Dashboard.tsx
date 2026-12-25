import { useEffect, useState } from 'react'
import { api } from '../api/client'
import { useNavigate } from 'react-router-dom'

export default function Dashboard() {
  const [unis, setUnis] = useState<any[]>([])
  const [name, setName] = useState('')
  const nav = useNavigate()
  const load = async () => { const r = await api.listUniverses(); setUnis(r.universes || []) }
  useEffect(() => { load() }, [])
  const create = async () => {
    if (!name) return
    const r = await api.createUniverse({ name, description: '', seed: 42, initial_rules: {}, factions: [], relationships: [] })
    setName('')
    load()
    nav('/universes/' + r.universe.id)
  }
  return (
    <div className="p-6 max-w-5xl mx-auto">
      <h1 className="text-3xl font-bold mb-4">Universes</h1>
      <div className="flex gap-2 mb-6">
        <input className="border p-2 rounded flex-1" placeholder="New universe name" value={name} onChange={e=>setName(e.target.value)} />
        <button onClick={create} className="bg-blue-600 text-white px-4 rounded">Create</button>
      </div>
      <div className="grid gap-3">
        {unis.map((u:any) => (
          <div key={u.id} className="bg-white dark:bg-gray-800 border rounded p-4 flex justify-between items-center">
            <div>
              <div className="font-bold">{u.name}</div>
              <div className="text-sm text-gray-500">{u.description}</div>
            </div>
            <div className="flex gap-2">
              <button onClick={()=>nav('/universes/'+u.id)} className="px-3 py-1 bg-blue-600 text-white rounded">Open</button>
              <button onClick={async()=>{ await api.duplicateUniverse(u.id); load() }} className="px-3 py-1 border rounded">Duplicate</button>
              <button onClick={async()=>{ if(confirm('Delete?')){ await api.deleteUniverse(u.id); load() } }} className="px-3 py-1 border rounded text-red-600">Delete</button>
            </div>
          </div>
        ))}
        {unis.length===0 && <div className="text-gray-500">No universes yet.</div>}
      </div>
    </div>
  )
}

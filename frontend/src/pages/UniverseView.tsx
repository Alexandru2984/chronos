import { useEffect, useState } from 'react'
import { useParams, useNavigate } from 'react-router-dom'
import { api } from '../api/client'
import TimelineGraph from '../components/TimelineGraph'
import { BarChart, Bar, XAxis, YAxis, Tooltip, ResponsiveContainer } from 'recharts'

export default function UniverseView() {
  const { id } = useParams()
  const nav = useNavigate()
  const [uni, setUni] = useState<any>(null)
  const [factions, setFactions] = useState<any[]>([])
  const [rels, setRels] = useState<any[]>([])
  const [timelines, setTimelines] = useState<any[]>([])
  const [tab, setTab] = useState('overview')

  const load = async () => {
    const r = await api.getUniverse(id!)
    setUni(r.universe); setFactions(r.factions||[]); setRels(r.relationships||[]); setTimelines(r.timelines||[])
  }
  useEffect(() => { load() }, [id])

  if (!uni) return <div className="p-6">Loading...</div>

  return (
    <div className="p-6 max-w-6xl mx-auto">
      <div className="flex items-center gap-3 mb-4">
        <button onClick={()=>nav('/')} className="text-blue-600">← Back</button>
        <h1 className="text-2xl font-bold">{uni.name}</h1>
      </div>
      <div className="flex gap-2 mb-4 flex-wrap">
        {['overview','factions','relationships','rules','events','timelines','simulation','compare','importexport'].map(t=>(
          <button key={t} onClick={()=>setTab(t)} className={`px-3 py-1 rounded ${tab===t?'bg-blue-600 text-white':'border'}`}>{t}</button>
        ))}
      </div>

      {tab==='overview' && (
        <div className="bg-white dark:bg-gray-800 border rounded p-4 space-y-2">
          <div><b>Description:</b> {uni.description}</div>
          <div><b>Seed:</b> {uni.seed}</div>
          <div><b>Schema:</b> {uni.schema_version}</div>
          <div><b>Archived:</b> {String(uni.archived)}</div>
          <button onClick={async()=>{ const n=prompt('New name',uni.name); if(n){ await api.updateUniverse(id!,{name:n}); load() } }} className="px-3 py-1 border rounded">Rename</button>
        </div>
      )}

      {tab==='factions' && <FactionsTab id={id!} factions={factions} reload={load} />}
      {tab==='relationships' && <RelsTab id={id!} factions={factions} rels={rels} reload={load} />}
      {tab==='rules' && <RulesTab id={id!} uni={uni} reload={load} />}
      {tab==='events' && <EventsTab timelines={timelines} />}
      {tab==='timelines' && <TimelinesTab timelines={timelines} reload={load} />}
      {tab==='simulation' && <SimTab timelines={timelines} reload={load} />}
      {tab==='compare' && <CompareTab timelines={timelines} />}
      {tab==='importexport' && <ImportExportTab id={id!} uni={uni} />}
    </div>
  )
}

function FactionsTab({ id, factions, reload }: any) {
  const [form, setForm] = useState<any>({ name: '', population: 100, food: 100, energy: 100, materials: 100, technology: 10, stability: 500 })
  return (
    <div className="space-y-4">
      <div className="bg-white border rounded p-4">
        <h3 className="font-bold mb-2">Add Faction</h3>
        <div className="grid grid-cols-2 gap-2">
          {['name','population','food','energy','materials','technology','stability'].map(k=>(
            <input key={k} className="border p-2 rounded" placeholder={k} value={form[k]} onChange={e=>setForm({...form,[k]:e.target.value})} />
          ))}
        </div>
        <button onClick={async()=>{ await api.createFaction(id, form); reload() }} className="mt-2 bg-blue-600 text-white px-3 py-1 rounded">Add</button>
      </div>
      <div className="space-y-2">
        {factions.map((f:any)=>(
          <div key={f.id} className="bg-white border rounded p-3 flex justify-between">
            <div>
              <b>{f.name}</b> pop={f.population} food={f.food} energy={f.energy} mat={f.materials} tech={f.technology} stab={f.stability}
            </div>
            <button onClick={async()=>{ if(confirm('Delete faction?')){ await api.deleteFaction(id, f.id); reload() } }} className="text-red-600">Delete</button>
          </div>
        ))}
      </div>
    </div>
  )
}

function RelsTab({ id, factions, rels, reload }: any) {
  const [src, setSrc] = useState('')
  const [tgt, setTgt] = useState('')
  const [score, setScore] = useState(0)
  return (
    <div className="space-y-4">
      <div className="bg-white border rounded p-4 flex gap-2 items-end">
        <select className="border p-2" value={src} onChange={e=>setSrc(e.target.value)}>
          <option value="">source</option>{factions.map((f:any)=><option key={f.id} value={f.id}>{f.name}</option>)}
        </select>
        <select className="border p-2" value={tgt} onChange={e=>setTgt(e.target.value)}>
          <option value="">target</option>{factions.map((f:any)=><option key={f.id} value={f.id}>{f.name}</option>)}
        </select>
        <input className="border p-2 w-20" type="number" value={score} onChange={e=>setScore(parseInt(e.target.value))} />
        <button onClick={async()=>{ if(src&&tgt){ await api.createRelationship(id,{source_faction_id:src,target_faction_id:tgt,score,status:score>=0?'cooperation':'hostility'}); reload() } }} className="bg-blue-600 text-white px-3 py-1 rounded">Add</button>
      </div>
      <div className="space-y-2">
        {rels.map((r:any)=>(
          <div key={r.id} className="bg-white border rounded p-3 flex justify-between">
            <div>{r.source_faction_id} → {r.target_faction_id}: {r.score} ({r.status})</div>
            <button onClick={async()=>{ await api.deleteRelationship(id, r.id); reload() }} className="text-red-600">Delete</button>
          </div>
        ))}
      </div>
    </div>
  )
}

function RulesTab({ id, uni, reload }: any) {
  const [jsonText, setJsonText] = useState(JSON.stringify(uni.initial_rules || {}, null, 2))
  return (
    <div className="bg-white border rounded p-4 space-y-2">
      <p className="text-sm text-gray-500">Edit universe initial rules JSON.</p>
      <textarea className="w-full border p-2 font-mono text-sm h-64" value={jsonText} onChange={e=>setJsonText(e.target.value)} />
      <button onClick={async()=>{
        try {
          const parsed = JSON.parse(jsonText)
          await api.updateUniverse(id, { initial_rules: parsed })
          reload()
          alert('Saved')
        } catch(e:any){ alert(e.message) }
      }} className="bg-blue-600 text-white px-3 py-1 rounded">Save</button>
    </div>
  )
}

function EventsTab({ timelines }: any) {
  const [tlId, setTlId] = useState(timelines[0]?.id || '')
  const [events, setEvents] = useState<any[]>([])
  const [form, setForm] = useState<any>({ name: '', trigger_type: 'scheduled', trigger_config: { tick: 1 }, effect_config: { food_delta: 10 } })
  useEffect(() => { if (tlId) api.listEvents(tlId).then(r=>setEvents(r.events||[])) }, [tlId])
  return (
    <div className="space-y-4">
      <select className="border p-2" value={tlId} onChange={e=>setTlId(e.target.value)}>
        {timelines.map((t:any)=><option key={t.id} value={t.id}>{t.name}</option>)}
      </select>
      <div className="bg-white border rounded p-4 space-y-2">
        <input className="border p-2 w-full" placeholder="Name" value={form.name} onChange={e=>setForm({...form,name:e.target.value})} />
        <select className="border p-2" value={form.trigger_type} onChange={e=>setForm({...form,trigger_type:e.target.value})}>
          <option value="scheduled">scheduled</option>
          <option value="conditional">conditional</option>
        </select>
        <textarea className="w-full border p-2 font-mono text-sm" value={JSON.stringify(form.trigger_config)} onChange={e=>{try{setForm({...form,trigger_config:JSON.parse(e.target.value)})}catch{}}} />
        <textarea className="w-full border p-2 font-mono text-sm" value={JSON.stringify(form.effect_config)} onChange={e=>{try{setForm({...form,effect_config:JSON.parse(e.target.value)})}catch{}}} />
        <button onClick={async()=>{ await api.createEvent(tlId, form); const r=await api.listEvents(tlId); setEvents(r.events||[]) }} className="bg-blue-600 text-white px-3 py-1 rounded">Add Event</button>
      </div>
      <div className="space-y-2">
        {events.map((e:any)=>(<div key={e.id} className="bg-white border rounded p-3">{e.name} [{e.trigger_type}] executed={String(e.executed)}</div>))}
      </div>
    </div>
  )
}

function TimelinesTab({ timelines, reload }: any) {
  return (
    <div className="space-y-3">
      <TimelineGraph timelines={timelines} />
      {timelines.map((t:any)=>(
        <div key={t.id} className="bg-white border rounded p-3 flex justify-between items-center">
          <div>
            <b>{t.name}</b> tick={t.current_tick} parent={t.parent_id||'root'} status={t.status}
          </div>
          <div className="flex gap-2">
            <button onClick={async()=>{
              const ft = prompt('Fork tick', String(t.current_tick))
              const name = prompt('Branch name', 'Branch')
              if (ft!==null && name) {
                await api.forkTimeline(t.id, { fork_tick: parseInt(ft), name })
                reload()
              }
            }} className="px-2 py-1 border rounded">Fork</button>
            <button onClick={async()=>{ if(confirm('Delete timeline?')){ await api.deleteTimeline(t.id); reload() } }} className="px-2 py-1 border rounded text-red-600">Delete</button>
          </div>
        </div>
      ))}
    </div>
  )
}

function SimTab({ timelines, reload }: any) {
  const [tlId, setTlId] = useState(timelines[0]?.id || '')
  const [ticks, setTicks] = useState(1)
  const [out, setOut] = useState('')
  const [snaps, setSnaps] = useState<any[]>([])
  useEffect(() => { if (tlId) api.listSnapshots(tlId).then(r=>setSnaps(r.snapshots||[])) }, [tlId])
  return (
    <div className="space-y-4">
      <select className="border p-2" value={tlId} onChange={e=>setTlId(e.target.value)}>
        {timelines.map((t:any)=><option key={t.id} value={t.id}>{t.name}</option>)}
      </select>
      <div className="flex gap-2 items-center">
        <input className="border p-2 w-24" type="number" value={ticks} onChange={e=>setTicks(parseInt(e.target.value))} />
        <button onClick={async()=>{
          const r = await api.simulate(tlId, { ticks, async: ticks>100 })
          setOut(JSON.stringify(r))
          const s = await api.listSnapshots(tlId); setSnaps(s.snapshots||[])
          reload()
        }} className="bg-blue-600 text-white px-3 py-1 rounded">Run</button>
      </div>
      {out && <pre className="bg-gray-100 p-2 text-xs overflow-auto">{out}</pre>}
      <div>
        <h3 className="font-bold">Snapshots</h3>
        {snaps.map((s:any)=>(
          <div key={s.tick} className="border rounded p-2 my-1">
            <b>Tick {s.tick}</b> hash={s.state_hash?.slice(0,12)}
            <pre className="text-xs overflow-auto">{JSON.stringify(s.state)}</pre>
          </div>
        ))}
      </div>
    </div>
  )
}

function CompareTab({ timelines }: any) {
  const [selected, setSelected] = useState<string[]>([])
  const [result, setResult] = useState<any>(null)
  const toggle = (id: string) => setSelected(s => s.includes(id) ? s.filter(x=>x!==id) : [...s,id])
  return (
    <div className="space-y-4">
      <div className="flex gap-2 flex-wrap">
        {timelines.map((t:any)=>(
          <label key={t.id} className="border rounded p-2">
            <input type="checkbox" checked={selected.includes(t.id)} onChange={()=>toggle(t.id)} /> {t.name}
          </label>
        ))}
      </div>
      <button onClick={async()=>{ const r=await api.compare({timeline_ids:selected}); setResult(r) }} className="bg-blue-600 text-white px-3 py-1 rounded">Compare</button>
      {result && (
        <ResponsiveContainer width="100%" height={200}>
          <BarChart data={selected.map((id:string)=>({id, pop: 0}))}>
            <XAxis dataKey="id" />
            <YAxis />
            <Tooltip />
            <Bar dataKey="pop" fill="#2563eb" />
          </BarChart>
        </ResponsiveContainer>
      )}
      {result && <pre className="bg-gray-100 p-2 text-xs overflow-auto">{JSON.stringify(result,null,2)}</pre>}
    </div>
  )
}

function ImportExportTab({ id }: any) {
  const [data, setData] = useState('')
  return (
    <div className="space-y-4">
      <button onClick={async()=>{ const r=await api.exportUniverse(id); setData(JSON.stringify(r,null,2)) }} className="bg-blue-600 text-white px-3 py-1 rounded">Export</button>
      <textarea className="w-full border p-2 font-mono text-sm h-48" value={data} onChange={e=>setData(e.target.value)} />
      <button onClick={async()=>{
        try { const parsed=JSON.parse(data); const r=await api.importUniverse(parsed); alert('Imported: '+r.universe.id) }
        catch(e:any){ alert(e.message) }
      }} className="bg-green-600 text-white px-3 py-1 rounded">Import (as new)</button>
    </div>
  )
}

import { useMemo } from 'react'
import { ReactFlow, Background, Controls, MiniMap } from "@xyflow/react"
import '@xyflow/react/dist/style.css'

export default function TimelineGraph({ timelines }: { timelines: any[] }) {
  const nodes = useMemo(() => timelines.map((t, i) => ({
    id: t.id,
    position: { x: (t.parent_id ? 250 : 0), y: i * 80 },
    data: { label: `${t.name} (tick ${t.current_tick})` },
  })), [timelines])
  const edges = useMemo(() => timelines.filter(t=>t.parent_id).map(t => ({ id: t.id+'-e', source: t.parent_id, target: t.id })), [timelines])
  return (
    <div style={{ height: 400 }} className="border rounded">
      <ReactFlow nodes={nodes} edges={edges} fitView>
        <Background />
        <Controls />
        <MiniMap />
      </ReactFlow>
    </div>
  )
}

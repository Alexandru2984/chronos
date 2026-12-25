import { useMemo } from 'react';
import {
  Background,
  Controls,
  MarkerType,
  MiniMap,
  ReactFlow,
  type Edge,
  type Node,
} from '@xyflow/react';
import '@xyflow/react/dist/style.css';
import type { Timeline } from '../types';

interface Props {
  timelines: Timeline[];
  activeId?: string;
  onSelect: (timelineId: string) => void;
  height?: number;
}

export function TimelineGraph({ timelines, activeId, onSelect, height = 420 }: Props) {
  const { nodes, edges } = useMemo(() => {
    const byId = new Map(timelines.map((t) => [t.id, t]));
    const depth = new Map<string, number>();
    const getDepth = (t: Timeline, seen = new Set<string>()): number => {
      const cached = depth.get(t.id);
      if (cached !== undefined) return cached;
      if (!t.parent_timeline_id || seen.has(t.id) || !byId.has(t.parent_timeline_id)) {
        depth.set(t.id, 0);
        return 0;
      }
      seen.add(t.id);
      const parent = byId.get(t.parent_timeline_id);
      const d = parent ? getDepth(parent, seen) + 1 : 0;
      depth.set(t.id, d);
      return d;
    };
    timelines.forEach((t) => getDepth(t));
    const columns = new Map<number, number>();
    const nodesOut: Node[] = timelines.map((t) => {
      const col = depth.get(t.id) ?? 0;
      const row = columns.get(col) ?? 0;
      columns.set(col, row + 1);
      return {
        id: t.id,
        position: { x: col * 290, y: row * 130 },
        data: {
          label: `${t.name}\nTick ${t.current_tick}${t.parent_timeline_id ? ` · fork @ ${t.fork_tick}` : ' · root'}`,
        },
        selected: t.id === activeId,
        style: {
          background: t.id === activeId ? 'var(--accent-soft)' : 'var(--surface)',
          color: 'var(--text)',
          border: `1px solid ${t.id === activeId ? 'var(--accent)' : 'var(--border)'}`,
          borderRadius: 10,
          padding: '10px 14px',
          whiteSpace: 'pre-line',
          fontWeight: 600,
          fontSize: 12,
          width: 240,
        },
      };
    });
    const edgesOut: Edge[] = timelines
      .filter((t) => t.parent_timeline_id && byId.has(t.parent_timeline_id))
      .map((t) => ({
        id: `${t.parent_timeline_id}->${t.id}`,
        source: t.parent_timeline_id!,
        target: t.id,
        label: `tick ${t.fork_tick}`,
        markerEnd: { type: MarkerType.ArrowClosed, color: 'var(--accent)' },
        style: { stroke: 'var(--accent)', strokeWidth: 2 },
        labelStyle: { fill: 'var(--muted)', fontSize: 10, fontWeight: 600 },
        labelBgStyle: { fill: 'var(--surface)', fillOpacity: 0.9 },
      }));
    return { nodes: nodesOut, edges: edgesOut };
  }, [timelines, activeId]);

  return (
    <div style={{ height, borderRadius: 12, overflow: 'hidden', border: '1px solid var(--border)', background: 'var(--surface-alt)' }}>
      <ReactFlow
        nodes={nodes}
        edges={edges}
        fitView
        onNodeClick={(_, node) => onSelect(node.id)}
        proOptions={{ hideAttribution: true }}
        nodesDraggable={false}
        nodesConnectable={false}
        elementsSelectable
      >
        <Background gap={20} color="var(--border)" />
        <Controls showInteractive={false} />
        <MiniMap pannable zoomable nodeColor="var(--accent)" />
      </ReactFlow>
    </div>
  );
}

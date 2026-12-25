import { Background, Controls, Handle, Position, ReactFlow, type Edge, type Node, type NodeProps } from '@xyflow/react';
import '@xyflow/react/dist/style.css';
import { useMemo } from 'react';
import { Link } from 'react-router-dom';
import type { Timeline } from '../api/types';
import { Badge } from './ui';

export const COLUMN = 250;
export const ROW = 96;

type TimelineNode = Node<{ timeline: Timeline }, 'timeline'>;

/**
 * Lays the lineage out as an indented tree: one row per timeline in depth-first
 * order, one column per generation, so nodes can never overlap.
 */
export function layoutTimelines(timelines: Timeline[]): { nodes: TimelineNode[]; edges: Edge[] } {
  const ids = new Set(timelines.map((t) => t.id));
  const children = new Map<string, Timeline[]>();
  for (const t of timelines) {
    const parent = t.parentId && ids.has(t.parentId) ? t.parentId : '';
    children.set(parent, [...(children.get(parent) ?? []), t]);
  }
  const nodes: TimelineNode[] = [];
  const edges: Edge[] = [];
  const visit = (timeline: Timeline, depth: number) => {
    nodes.push({
      id: timeline.id,
      type: 'timeline',
      position: { x: depth * COLUMN, y: nodes.length * ROW },
      data: { timeline },
    });
    const next = [...(children.get(timeline.id) ?? [])].sort((a, b) => a.forkTick - b.forkTick);
    for (const child of next) {
      edges.push({ id: `${timeline.id}-${child.id}`, source: timeline.id, target: child.id, type: 'smoothstep', label: `t ${child.forkTick}` });
      visit(child, depth + 1);
    }
  };
  for (const root of children.get('') ?? []) visit(root, 0);
  return { nodes, edges };
}

function TimelineCard({ data }: NodeProps<TimelineNode>) {
  const t = data.timeline;
  return (
    <div className="w-48 rounded-lg border border-line bg-surface p-2 text-left text-ink shadow-sm">
      <Handle type="target" position={Position.Left} isConnectable={false} />
      <Link to={`/timelines/${t.id}`} className="nodrag nopan pointer-events-auto block truncate text-sm font-semibold hover:underline" title={t.name}>
        {t.name}
      </Link>
      <p className="flex flex-wrap items-center gap-1 text-xs text-muted">
        <span>
          {t.parentId ? `ticks ${t.forkTick}–${t.currentTick}` : `root · tick ${t.currentTick}`}
        </span>
        {t.status === 'archived' && <Badge>archived</Badge>}
        {t.activeJobId && <Badge tone="accent">running</Badge>}
      </p>
      <Handle type="source" position={Position.Bottom} isConnectable={false} style={{ left: 16 }} />
    </div>
  );
}

const nodeTypes = { timeline: TimelineCard };

export function TimelineGraph({ timelines }: { timelines: Timeline[] }) {
  const { nodes, edges } = useMemo(() => layoutTimelines(timelines), [timelines]);
  return (
    <div className="h-80 w-full overflow-hidden rounded-xl border border-line bg-surface md:h-96" role="region" aria-label="Timeline graph">
      <ReactFlow
        // A new set of timelines is framed again.
        key={nodes.map((n) => n.id).join()}
        nodes={nodes}
        edges={edges}
        nodeTypes={nodeTypes}
        nodesDraggable={false}
        nodesConnectable={false}
        nodesFocusable={false}
        edgesFocusable={false}
        fitView
        fitViewOptions={{ maxZoom: 1, padding: 0.15 }}
        minZoom={0.2}
      >
        <Background />
        <Controls showInteractive={false} />
      </ReactFlow>
    </div>
  );
}

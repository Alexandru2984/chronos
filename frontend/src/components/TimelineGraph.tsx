import { useMemo } from 'react';
import {
  Background,
  BackgroundVariant,
  Controls,
  Handle,
  MarkerType,
  Position,
  ReactFlow,
  type Edge,
  type Node,
  type NodeProps,
} from '@xyflow/react';
import '@xyflow/react/dist/style.css';
import type { Timeline } from '../api/types';
import { useTheme } from '../theme/ThemeContext';

interface TimelineNodeData extends Record<string, unknown> {
  nodeId: string;
  label: string;
  tick: number;
  status: string;
  isCurrent: boolean;
  isRoot: boolean;
  onSelect?: (id: string) => void;
}

function TimelineNode({ data }: NodeProps) {
  const d = data as TimelineNodeData;
  return (
    <div
      className={`w-56 rounded-xl border-2 px-3 py-2.5 shadow-sm transition ${
        d.isCurrent
          ? 'border-brand-500 bg-brand-50 text-brand-950 dark:bg-brand-950/70 dark:text-brand-50'
          : 'border-slate-200 bg-white text-slate-800 hover:border-brand-400 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-100'
      }`}
    >
      <Handle type="target" position={Position.Top} className="!h-2 !w-2 !border-0 !bg-brand-400" />
      <button
        type="button"
        className="w-full text-left"
        onClick={() => d.onSelect?.(d.nodeId)}
        aria-label={`Open timeline ${d.label}`}
      >
        <div className="flex items-center justify-between gap-2">
          <span className="truncate text-sm font-semibold">{d.label}</span>
          {d.status === 'archived' && <span className="rounded bg-amber-100 px-1.5 py-0.5 text-[10px] font-medium text-amber-800 dark:bg-amber-900/60 dark:text-amber-200">Archived</span>}
        </div>
        <div className="mt-1 flex items-center justify-between text-[11px] opacity-75">
          <span>{d.isRoot ? 'Root timeline' : 'Branch'}</span>
          <span className="font-mono">tick {d.tick}</span>
        </div>
      </button>
      <Handle type="source" position={Position.Bottom} className="!h-2 !w-2 !border-0 !bg-brand-400" />
    </div>
  );
}

const nodeTypes = { timeline: TimelineNode };

export function TimelineGraph({
  timelines,
  currentTimelineId,
  onSelect,
  height = 320,
}: {
  timelines: Timeline[];
  currentTimelineId?: string;
  onSelect?: (id: string) => void;
  height?: number;
}) {
  const { theme } = useTheme();

  const { nodes, edges } = useMemo(() => {
    const byId = new Map(timelines.map((t) => [t.id, t]));
    const children = new Map<string | null, Timeline[]>();
    for (const t of timelines) {
      const key = t.parent_timeline_id && byId.has(t.parent_timeline_id) ? t.parent_timeline_id : null;
      const list = children.get(key) ?? [];
      list.push(t);
      children.set(key, list);
    }
    for (const list of children.values()) {
      list.sort((a, b) => a.created_at.localeCompare(b.created_at) || a.name.localeCompare(b.name));
    }
    const roots = timelines.filter((t) => !t.parent_timeline_id || !byId.has(t.parent_timeline_id));
    const nodesOut: Node<TimelineNodeData>[] = [];
    const edgesOut: Edge[] = [];
    let row = 0;
    const walk = (t: Timeline, depth: number) => {
      const y = row * 125;
      row++;
      const data: TimelineNodeData = {
        nodeId: t.id,
        label: t.name,
        tick: t.current_tick,
        status: t.status,
        isCurrent: t.id === currentTimelineId,
        isRoot: !t.parent_timeline_id,
        onSelect,
      };
      nodesOut.push({
        id: t.id,
        type: 'timeline',
        position: { x: depth * 290, y },
        data,
        draggable: false,
      });
      const kids = children.get(t.id) ?? [];
      for (const child of kids) {
        edgesOut.push({
          id: `${t.id}->${child.id}`,
          source: t.id,
          target: child.id,
          label: `fork @ ${child.fork_tick}`,
          type: 'smoothstep',
          markerEnd: { type: MarkerType.ArrowClosed, color: theme === 'dark' ? '#818cf8' : '#6366f1' },
          style: { stroke: theme === 'dark' ? '#818cf8' : '#6366f1', strokeWidth: 1.5 },
          labelStyle: { fontSize: 11 },
        });
        walk(child, depth + 1);
      }
    };
    for (const root of roots) walk(root, 0);
    return { nodes: nodesOut, edges: edgesOut };
  }, [timelines, currentTimelineId, onSelect, theme]);

  if (timelines.length === 0) return null;

  return (
    <div style={{ height }} className="w-full overflow-hidden rounded-xl border bg-slate-50 dark:bg-slate-900/60">
      <ReactFlow
        key={`${timelines.map((t) => t.id).join(',')}-${currentTimelineId ?? ''}-${theme}`}
        nodes={nodes}
        edges={edges}
        nodeTypes={nodeTypes}
        fitView
        fitViewOptions={{ padding: 0.25 }}
        minZoom={0.3}
        maxZoom={1.6}
        nodesConnectable={false}
        nodesDraggable={false}
        elementsSelectable={false}
        colorMode={theme}
        proOptions={{ hideAttribution: true }}
      >
        <Background variant={BackgroundVariant.Dots} gap={18} size={1} />
        <Controls showInteractive={false} />
      </ReactFlow>
    </div>
  );
}

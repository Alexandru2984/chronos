import { useMemo } from 'react';
import {
  Background,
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
import { GitBranch } from 'lucide-react';
import type { Timeline } from '../types/chronos';

interface TimelineNodeData extends Record<string, unknown> {
  timeline: Timeline;
  selected: boolean;
}

function TimelineNodeCard({ data }: NodeProps<Node<TimelineNodeData>>) {
  const { timeline, selected } = data;
  const archived = timeline.status === 'archived';
  return (
    <div
      className={`min-w-[200px] rounded-xl border px-3.5 py-2.5 shadow-md transition-all ${
        selected
          ? 'border-cyan-500 bg-cyan-50/95 ring-2 ring-cyan-500/40 dark:bg-slate-900 dark:border-cyan-400'
          : 'border-slate-300 bg-white hover:border-cyan-400 dark:border-slate-700 dark:bg-slate-900'
      } ${archived ? 'opacity-70' : ''}`}
    >
      <Handle type="target" position={Position.Left} className="!bg-cyan-500 !w-2 !h-2" />
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-1.5 font-semibold text-xs text-slate-900 dark:text-slate-100 truncate">
          <GitBranch className="h-3.5 w-3.5 text-cyan-500 shrink-0" />
          <span className="truncate">{timeline.name}</span>
        </div>
        {timeline.is_root && (
          <span className="rounded bg-indigo-500/20 px-1.5 py-0.5 text-[10px] font-semibold text-indigo-700 dark:text-indigo-300">
            ROOT
          </span>
        )}
      </div>
      <div className="mt-1.5 flex items-center justify-between text-[11px] text-slate-600 dark:text-slate-400 font-mono">
        <span>Tick: {timeline.current_tick}</span>
        {!timeline.is_root && <span>Fork @{timeline.fork_tick}</span>}
      </div>
      {archived && (
        <div className="mt-1 text-[10px] uppercase tracking-wider text-amber-600 dark:text-amber-400">
          Archived
        </div>
      )}
      <Handle type="source" position={Position.Right} className="!bg-cyan-500 !w-2 !h-2" />
    </div>
  );
}

const nodeTypes = { timelineNode: TimelineNodeCard };

export function TimelineGraph({
  timelines,
  selectedTimelineId,
  onSelectTimeline,
}: {
  timelines: Timeline[];
  selectedTimelineId: string;
  onSelectTimeline: (id: string) => void;
}) {
  const { nodes, edges } = useMemo(() => {
    const childrenMap = new Map<string, Timeline[]>();
    const roots: Timeline[] = [];
    for (const tl of timelines) {
      if (!tl.parent_timeline_id) {
        roots.push(tl);
      } else {
        const list = childrenMap.get(tl.parent_timeline_id) || [];
        list.push(tl);
        childrenMap.set(tl.parent_timeline_id, list);
      }
    }

    const laidOutNodes: Node<TimelineNodeData>[] = [];
    const laidOutEdges: Edge[] = [];
    let rowCounter = 0;

    const place = (tl: Timeline, depth: number) => {
      const myRow = rowCounter;
      rowCounter++;
      laidOutNodes.push({
        id: tl.id,
        type: 'timelineNode',
        position: { x: depth * 280 + 24, y: myRow * 105 + 24 },
        data: { timeline: tl, selected: tl.id === selectedTimelineId },
      });

      if (tl.parent_timeline_id) {
        laidOutEdges.push({
          id: `${tl.parent_timeline_id}->${tl.id}`,
          source: tl.parent_timeline_id,
          target: tl.id,
          label: `fork @${tl.fork_tick}`,
          animated: tl.id === selectedTimelineId,
          style: { stroke: tl.id === selectedTimelineId ? '#06b6d4' : '#64748b', strokeWidth: 2 },
          labelStyle: { fontSize: 11, fill: '#94a3b8' },
          markerEnd: { type: MarkerType.ArrowClosed, color: tl.id === selectedTimelineId ? '#06b6d4' : '#64748b' },
        });
      }

      const kids = childrenMap.get(tl.id) || [];
      kids.sort((a, b) => a.fork_tick - b.fork_tick || a.created_at.localeCompare(b.created_at));
      for (const kid of kids) {
        place(kid, depth + 1);
      }
    };

    for (const root of roots) {
      place(root, 0);
    }

    return { nodes: laidOutNodes, edges: laidOutEdges };
  }, [timelines, selectedTimelineId]);

  return (
    <div className="h-[320px] w-full rounded-xl border border-slate-200 bg-slate-100/70 dark:border-slate-800 dark:bg-slate-950/70 overflow-hidden">
      <ReactFlow
        nodes={nodes}
        edges={edges}
        nodeTypes={nodeTypes}
        onNodeClick={(_, node) => onSelectTimeline(node.id)}
        fitView
        fitViewOptions={{ padding: 0.25 }}
        nodesDraggable={false}
        nodesConnectable={false}
      >
        <Background gap={20} size={1} />
        <Controls showInteractive={false} />
      </ReactFlow>
    </div>
  );
}

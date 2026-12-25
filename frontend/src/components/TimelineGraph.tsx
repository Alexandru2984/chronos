import { useMemo } from 'react';
import {
  Background,
  Controls,
  Handle,
  MiniMap,
  Position,
  ReactFlow,
  type Edge,
  type Node,
  type NodeProps,
} from '@xyflow/react';
import '@xyflow/react/dist/style.css';
import { GitBranch, Layers } from 'lucide-react';
import type { Timeline } from '../types/chronos';

interface TimelineNodeData {
  timeline: Timeline;
  selected: boolean;
  onSelect: (id: string) => void;
  [key: string]: unknown;
}

function TimelineNode({ data }: NodeProps<Node<TimelineNodeData>>) {
  const { timeline, selected, onSelect } = data;
  return (
    <div
      onClick={() => onSelect(timeline.id)}
      role="button"
      tabIndex={0}
      onKeyDown={(e) => {
        if (e.key === 'Enter' || e.key === ' ') {
          e.preventDefault();
          onSelect(timeline.id);
        }
      }}
      className={`min-w-[210px] rounded-xl border-2 px-4 py-3 shadow-md transition cursor-pointer ${
        selected
          ? 'border-cosmos-500 bg-cosmos-50 dark:bg-cosmos-950/90 ring-2 ring-cosmos-500/30'
          : 'border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 hover:border-cosmos-400'
      }`}
    >
      <Handle type="target" position={Position.Left} className="!bg-cosmos-500 !w-2.5 !h-2.5" />
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-1.5 font-semibold text-sm text-slate-900 dark:text-white truncate">
          {timeline.is_root ? (
            <Layers className="w-4 h-4 text-cosmos-500 shrink-0" />
          ) : (
            <GitBranch className="w-4 h-4 text-emerald-500 shrink-0" />
          )}
          <span className="truncate">{timeline.name}</span>
        </div>
        {timeline.is_root && (
          <span className="text-[10px] uppercase tracking-wider px-1.5 py-0.5 rounded bg-cosmos-500/15 text-cosmos-600 dark:text-cosmos-300 font-semibold">
            Root
          </span>
        )}
        {timeline.status === 'archived' && (
          <span className="text-[10px] uppercase tracking-wider px-1.5 py-0.5 rounded bg-amber-500/15 text-amber-600 dark:text-amber-300 font-semibold">
            Archived
          </span>
        )}
      </div>

      <div className="mt-2 flex items-center justify-between text-xs text-slate-600 dark:text-slate-400">
        <span>Fork: t={timeline.fork_tick}</span>
        <span className="font-mono font-semibold text-slate-900 dark:text-slate-100">
          Tick {timeline.current_tick}
        </span>
      </div>
      <Handle type="source" position={Position.Right} className="!bg-cosmos-500 !w-2.5 !h-2.5" />
    </div>
  );
}

const nodeTypes = { timelineNode: TimelineNode };

interface TimelineGraphProps {
  timelines: Timeline[];
  selectedId: string;
  onSelect: (id: string) => void;
}

export function TimelineGraph({ timelines, selectedId, onSelect }: TimelineGraphProps) {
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

    const builtNodes: Node<TimelineNodeData>[] = [];
    const builtEdges: Edge[] = [];
    let rowCursor = 0;

    const visit = (tl: Timeline, depth: number): number => {
      const kids = childrenMap.get(tl.id) || [];
      let y: number;
      if (kids.length === 0) {
        y = rowCursor * 130;
        rowCursor++;
      } else {
        const childYs = kids.map((k) => visit(k, depth + 1));
        y = (Math.min(...childYs) + Math.max(...childYs)) / 2;
      }

      builtNodes.push({
        id: tl.id,
        type: 'timelineNode',
        position: { x: depth * 290, y },
        data: { timeline: tl, selected: tl.id === selectedId, onSelect },
      });

      if (tl.parent_timeline_id) {
        builtEdges.push({
          id: `${tl.parent_timeline_id}->${tl.id}`,
          source: tl.parent_timeline_id,
          target: tl.id,
          label: `fork @ t=${tl.fork_tick}`,
          animated: tl.id === selectedId,
          style: {
            stroke: tl.id === selectedId ? '#3b66f5' : '#64748b',
            strokeWidth: tl.id === selectedId ? 2.5 : 1.75,
          },
          labelStyle: { fill: '#94a3b8', fontSize: 11, fontWeight: 500 },
          labelBgStyle: { fill: 'transparent' },
        });
      }
      return y;
    };

    for (const r of roots) {
      visit(r, 0);
    }

    return { nodes: builtNodes, edges: builtEdges };
  }, [timelines, selectedId, onSelect]);

  return (
    <div className="h-[340px] w-full rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-100/70 dark:bg-slate-900/70 overflow-hidden">
      <ReactFlow
        nodes={nodes}
        edges={edges}
        nodeTypes={nodeTypes}
        fitView
        fitViewOptions={{ padding: 0.25 }}
        proOptions={{ hideAttribution: true }}
      >
        <Background gap={20} size={1} color="#475569" />
        <Controls />
        <MiniMap
          pannable
          zoomable
          nodeColor={(n) => (n.id === selectedId ? '#3b66f5' : '#64748b')}
          className="!bg-slate-200/80 dark:!bg-slate-900/90"
        />
      </ReactFlow>
    </div>
  );
}

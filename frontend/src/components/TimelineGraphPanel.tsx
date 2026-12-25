import { useMemo } from 'react';
import {
  Background,
  Controls,
  MarkerType,
  ReactFlow,
  type Edge,
  type Node,
} from '@xyflow/react';
import '@xyflow/react/dist/style.css';
import { GitBranch } from 'lucide-react';
import type { Timeline } from '../types/models';

interface TimelineGraphPanelProps {
  timelines: Timeline[];
  selectedTimelineId: string;
  onSelectTimeline: (id: string) => void;
}

export function TimelineGraphPanel({
  timelines,
  selectedTimelineId,
  onSelectTimeline,
}: TimelineGraphPanelProps) {
  const { nodes, edges } = useMemo(() => {
    const byId = new Map<string, Timeline>();
    timelines.forEach((t) => byId.set(t.id, t));

    // Compute DAG depth from root for each timeline
    const depthMemo = new Map<string, number>();
    const getDepth = (id: string, guard = 0): number => {
      if (guard > 50) return 0;
      if (depthMemo.has(id)) return depthMemo.get(id)!;
      const tl = byId.get(id);
      if (!tl || !tl.parent_timeline_id || !byId.has(tl.parent_timeline_id)) {
        depthMemo.set(id, 0);
        return 0;
      }
      const d = getDepth(tl.parent_timeline_id, guard + 1) + 1;
      depthMemo.set(id, d);
      return d;
    };

    const columns = new Map<number, Timeline[]>();
    timelines.forEach((tl) => {
      const d = getDepth(tl.id);
      const col = columns.get(d) ?? [];
      col.push(tl);
      columns.set(d, col);
    });

    const rfNodes: Node[] = [];
    const rfEdges: Edge[] = [];

    Array.from(columns.entries())
      .sort(([a], [b]) => a - b)
      .forEach(([depth, colTimelines]) => {
        colTimelines.forEach((tl, rowIdx) => {
          const isSelected = tl.id === selectedTimelineId;
          rfNodes.push({
            id: tl.id,
            position: { x: depth * 290 + 30, y: rowIdx * 130 + 30 },
            data: {
              label: (
                <div className="text-left space-y-1">
                  <div className="flex items-center justify-between gap-2">
                    <span className="font-bold text-xs truncate">{tl.name}</span>
                    <span
                      className={`text-[10px] px-1.5 py-0.5 rounded font-semibold ${
                        tl.status === 'archived'
                          ? 'bg-slate-200 text-slate-700'
                          : 'bg-sky-500/20 text-sky-600 dark:text-sky-300'
                      }`}
                    >
                      {tl.status}
                    </span>
                  </div>
                  <div className="text-[11px] opacity-80 flex items-center justify-between">
                    <span>Fork: #{tl.fork_tick}</span>
                    <span className="font-mono font-semibold">Tick #{tl.current_tick}</span>
                  </div>
                  {tl.latest_state_hash && (
                    <div className="text-[10px] font-mono opacity-60 truncate">
                      SHA256: {tl.latest_state_hash.slice(0, 12)}…
                    </div>
                  )}
                </div>
              ),
            },
            style: {
              width: 225,
              borderRadius: '12px',
              padding: '10px 12px',
              border: isSelected ? '2px solid #0284c7' : '1px solid #475569',
              background: isSelected ? 'rgba(14, 165, 233, 0.14)' : 'rgba(15, 23, 42, 0.04)',
              color: 'inherit',
              cursor: 'pointer',
              boxShadow: isSelected ? '0 0 0 3px rgba(14, 165, 233, 0.2)' : 'none',
            },
          });

          if (tl.parent_timeline_id && byId.has(tl.parent_timeline_id)) {
            rfEdges.push({
              id: `e-${tl.parent_timeline_id}-${tl.id}`,
              source: tl.parent_timeline_id,
              target: tl.id,
              label: `Fork @ Tick ${tl.fork_tick}`,
              animated: isSelected,
              markerEnd: { type: MarkerType.ArrowClosed, color: '#0284c7' },
              style: { stroke: isSelected ? '#0284c7' : '#64748b', strokeWidth: isSelected ? 2.2 : 1.5 },
              labelStyle: { fontSize: 10, fontWeight: 600, fill: '#0284c7' },
            });
          }
        });
      });

    return { nodes: rfNodes, edges: rfEdges };
  }, [timelines, selectedTimelineId]);

  return (
    <div className="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 overflow-hidden shadow-sm">
      <div className="px-4 py-2.5 border-b border-slate-200 dark:border-slate-800 flex items-center justify-between">
        <div className="flex items-center gap-2 text-sm font-semibold">
          <GitBranch className="w-4 h-4 text-sky-500" />
          Interactive Branching Timeline Graph ({timelines.length} timelines)
        </div>
        <span className="text-xs text-slate-500 dark:text-slate-400">
          Click any timeline node to inspect or advance it
        </span>
      </div>
      <div className="h-64 sm:h-72 w-full" data-testid="timeline-graph-canvas">
        <ReactFlow
          nodes={nodes}
          edges={edges}
          fitView
          fitViewOptions={{ padding: 0.25 }}
          onNodeClick={(_, node) => onSelectTimeline(node.id)}
          proOptions={{ hideAttribution: true }}
        >
          <Background gap={18} size={1} />
          <Controls showInteractive={false} />
        </ReactFlow>
      </div>
    </div>
  );
}

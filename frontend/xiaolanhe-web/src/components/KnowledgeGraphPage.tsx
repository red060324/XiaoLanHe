import { FormEvent, PointerEvent, WheelEvent, useEffect, useMemo, useRef, useState } from 'react';
import {
  fetchKnowledgeGraph,
  fetchKnowledgeGraphLabels,
  KnowledgeGraphEdge,
  KnowledgeGraphNode
} from '../lib/api';

type KnowledgeGraphPageProps = {
  initialLabel?: string;
  onInitialLabelConsumed?: () => void;
  onAskAssistant: (prompt: string) => void;
};

type Point = { x: number; y: number };

const QUICK_LABELS = [
  { label: '黑神话：悟空', title: '黑神话：悟空' },
  { label: '艾尔登法环', title: '艾尔登法环' },
  { label: '博德之门3', title: '博德之门3' },
  { label: '赛博朋克 2077', title: '赛博朋克 2077' },
  { label: 'Apex Legends™', title: 'Apex 英雄' },
  { label: 'Counter-Strike 2', title: 'CS2' },
  { label: 'Monster Hunter Wilds', title: '怪猎荒野' },
  { label: '*', title: '全局图谱' }
] as const;

const TYPE_COLORS: Record<string, string> = {
  content: '#2563eb',
  organization: '#7c3aed',
  person: '#db2777',
  artifact: '#0891b2',
  event: '#ea580c',
  location: '#16a34a',
  category: '#ca8a04',
  concept: '#475569'
};

function colorForType(entityType: string): string {
  const key = (entityType || '').toLowerCase().trim();
  return TYPE_COLORS[key] ?? '#3b82f6';
}

function hashSeed(input: string): number {
  let h = 2166136261;
  for (let i = 0; i < input.length; i += 1) {
    h ^= input.charCodeAt(i);
    h = Math.imul(h, 16777619);
  }
  return Math.abs(h);
}

/**
 * Deterministic Fruchterman-Reingold force-directed layout so graphs render
 * cleanly on initial paint with zero external graph-engine bundle overhead.
 */
function computeForceLayout(
  nodes: KnowledgeGraphNode[],
  edges: KnowledgeGraphEdge[],
  centerLabel: string
): Record<string, Point> {
  const count = nodes.length;
  const positions: Record<string, Point> = {};
  if (count === 0) return positions;

  const width = 920;
  const height = 600;
  const cx = width / 2;
  const cy = height / 2;
  const radius = Math.min(width, height) * 0.34;

  const xs = new Float64Array(count);
  const ys = new Float64Array(count);
  const indexById = new Map<string, number>();

  nodes.forEach((node, idx) => {
    indexById.set(node.id, idx);
    if (centerLabel !== '*' && node.label.toLowerCase() === centerLabel.toLowerCase()) {
      xs[idx] = cx;
      ys[idx] = cy;
    } else {
      const angle = (2 * Math.PI * idx) / Math.max(1, count) + (hashSeed(node.id) % 17) * 0.01;
      const ring = radius * (0.65 + ((hashSeed(node.label) % 100) / 100) * 0.45);
      xs[idx] = cx + Math.cos(angle) * ring;
      ys[idx] = cy + Math.sin(angle) * ring;
    }
  });

  const edgePairs: Array<[number, number]> = [];
  for (const edge of edges) {
    const u = indexById.get(edge.source);
    const v = indexById.get(edge.target);
    if (u !== undefined && v !== undefined && u !== v) {
      edgePairs.push([u, v]);
    }
  }

  const area = width * height;
  const k = Math.sqrt(area / Math.max(count, 1)) * 0.62;
  const iterations = count > 80 ? 85 : 120;
  const dx = new Float64Array(count);
  const dy = new Float64Array(count);

  for (let iter = 0; iter < iterations; iter += 1) {
    dx.fill(0);
    dy.fill(0);
    const temp = (1 - iter / iterations) * 34 + 1.2;

    for (let i = 0; i < count; i += 1) {
      for (let j = i + 1; j < count; j += 1) {
        let vx = xs[i] - xs[j];
        let vy = ys[i] - ys[j];
        let dist = Math.hypot(vx, vy);
        if (dist < 0.01) {
          vx = 0.5;
          vy = 0.5;
          dist = 0.71;
        }
        const repulse = (k * k) / dist;
        const fx = (vx / dist) * repulse;
        const fy = (vy / dist) * repulse;
        dx[i] += fx;
        dy[i] += fy;
        dx[j] -= fx;
        dy[j] -= fy;
      }
    }

    for (const [u, v] of edgePairs) {
      const vx = xs[u] - xs[v];
      const vy = ys[u] - ys[v];
      const dist = Math.max(0.01, Math.hypot(vx, vy));
      const attract = (dist * dist) / (k * 1.15);
      const fx = (vx / dist) * attract;
      const fy = (vy / dist) * attract;
      dx[u] -= fx;
      dy[u] -= fy;
      dx[v] += fx;
      dy[v] += fy;
    }

    for (let i = 0; i < count; i += 1) {
      dx[i] += (cx - xs[i]) * 0.045;
      dy[i] += (cy - ys[i]) * 0.045;
      const disp = Math.max(0.01, Math.hypot(dx[i], dy[i]));
      const step = Math.min(disp, temp);
      xs[i] = Math.min(width - 48, Math.max(48, xs[i] + (dx[i] / disp) * step));
      ys[i] = Math.min(height - 42, Math.max(42, ys[i] + (dy[i] / disp) * step));
    }
  }

  nodes.forEach((node, idx) => {
    positions[node.id] = { x: Math.round(xs[idx] * 10) / 10, y: Math.round(ys[idx] * 10) / 10 };
  });
  return positions;
}

export default function KnowledgeGraphPage({
  initialLabel,
  onInitialLabelConsumed,
  onAskAssistant
}: KnowledgeGraphPageProps) {
  const [activeLabel, setActiveLabel] = useState(initialLabel?.trim() || '黑神话：悟空');
  const [searchInput, setSearchInput] = useState(initialLabel?.trim() || '黑神话：悟空');
  const [maxDepth, setMaxDepth] = useState(2);
  const [maxNodes, setMaxNodes] = useState(60);
  const [nodes, setNodes] = useState<KnowledgeGraphNode[]>([]);
  const [edges, setEdges] = useState<KnowledgeGraphEdge[]>([]);
  const [isTruncated, setIsTruncated] = useState(false);
  const [labels, setLabels] = useState<string[]>([]);
  const [totalLabels, setTotalLabels] = useState(0);
  const [showSuggestions, setShowSuggestions] = useState(false);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [positions, setPositions] = useState<Record<string, Point>>({});
  const [selectedNodeId, setSelectedNodeId] = useState<string | null>(null);
  const [selectedEdgeId, setSelectedEdgeId] = useState<string | null>(null);
  const [hoveredNodeId, setHoveredNodeId] = useState<string | null>(null);
  const [transform, setTransform] = useState({ x: 0, y: 0, scale: 1 });

  const svgRef = useRef<SVGSVGElement | null>(null);
  const dragRef = useRef<
    | { kind: 'node'; id: string; startX: number; startY: number; origX: number; origY: number }
    | { kind: 'pan'; startX: number; startY: number; origX: number; origY: number }
    | null
  >(null);

  useEffect(() => {
    if (initialLabel && initialLabel.trim()) {
      const next = initialLabel.trim();
      setActiveLabel(next);
      setSearchInput(next);
      onInitialLabelConsumed?.();
    }
  }, [initialLabel, onInitialLabelConsumed]);

  useEffect(() => {
    const controller = new AbortController();
    void fetchKnowledgeGraphLabels(searchInput === '*' ? '' : searchInput, 40, controller.signal)
      .then((res) => {
        setLabels(res.items);
        setTotalLabels(res.totalCount);
      })
      .catch(() => {
        // Ignore transient label-autocomplete cancellations.
      });
    return () => controller.abort();
  }, [searchInput]);

  useEffect(() => {
    const controller = new AbortController();
    setLoading(true);
    setError(null);
    setSelectedEdgeId(null);
    void fetchKnowledgeGraph(activeLabel, maxDepth, maxNodes, controller.signal)
      .then((res) => {
        setNodes(res.nodes);
        setEdges(res.edges);
        setIsTruncated(res.isTruncated);
        setPositions(computeForceLayout(res.nodes, res.edges, activeLabel));
        setTransform({ x: 0, y: 0, scale: 1 });
        const focus =
          res.nodes.find((n) => n.label.toLowerCase() === activeLabel.toLowerCase()) ??
          res.nodes[0] ??
          null;
        setSelectedNodeId(focus ? focus.id : null);
      })
      .catch((err) => {
        if (!controller.signal.aborted) {
          setError(err instanceof Error ? err.message : '知识图谱加载失败');
        }
      })
      .finally(() => {
        if (!controller.signal.aborted) setLoading(false);
      });
    return () => controller.abort();
  }, [activeLabel, maxDepth, maxNodes]);

  const degreeById = useMemo(() => {
    const map = new Map<string, number>();
    for (const edge of edges) {
      map.set(edge.source, (map.get(edge.source) ?? 0) + 1);
      map.set(edge.target, (map.get(edge.target) ?? 0) + 1);
    }
    return map;
  }, [edges]);

  const nodeById = useMemo(() => {
    const map = new Map<string, KnowledgeGraphNode>();
    for (const node of nodes) map.set(node.id, node);
    return map;
  }, [nodes]);

  const activeHighlightId = hoveredNodeId ?? selectedNodeId;
  const neighborSet = useMemo(() => {
    const set = new Set<string>();
    if (!activeHighlightId) return set;
    set.add(activeHighlightId);
    for (const edge of edges) {
      if (edge.source === activeHighlightId) set.add(edge.target);
      if (edge.target === activeHighlightId) set.add(edge.source);
    }
    return set;
  }, [activeHighlightId, edges]);

  const selectedNode = selectedNodeId ? nodeById.get(selectedNodeId) ?? null : null;
  const selectedEdge = selectedEdgeId ? edges.find((e) => e.id === selectedEdgeId) ?? null : null;

  const selectedNodeEdges = useMemo(() => {
    if (!selectedNode) return [];
    return edges.filter((e) => e.source === selectedNode.id || e.target === selectedNode.id);
  }, [edges, selectedNode]);

  const entityTypesPresent = useMemo(() => {
    const set = new Set<string>();
    for (const node of nodes) set.add(node.entityType || 'concept');
    return Array.from(set).slice(0, 7);
  }, [nodes]);

  function handleSearchSubmit(event: FormEvent) {
    event.preventDefault();
    const target = searchInput.trim() || '*';
    setShowSuggestions(false);
    setActiveLabel(target);
  }

  function handleCanvasWheel(event: WheelEvent<SVGSVGElement>) {
    event.preventDefault();
    const delta = event.deltaY < 0 ? 1.12 : 0.89;
    setTransform((cur) => ({
      ...cur,
      scale: Math.min(2.6, Math.max(0.45, Number((cur.scale * delta).toFixed(3))))
    }));
  }

  function handleCanvasPointerDown(event: PointerEvent<SVGSVGElement>) {
    if ((event.target as HTMLElement)?.dataset?.graphNode) return;
    dragRef.current = {
      kind: 'pan',
      startX: event.clientX,
      startY: event.clientY,
      origX: transform.x,
      origY: transform.y
    };
  }

  function handleNodePointerDown(event: PointerEvent<SVGGElement>, nodeId: string) {
    event.stopPropagation();
    const pt = positions[nodeId];
    if (!pt) return;
    dragRef.current = {
      kind: 'node',
      id: nodeId,
      startX: event.clientX,
      startY: event.clientY,
      origX: pt.x,
      origY: pt.y
    };
    setSelectedNodeId(nodeId);
    setSelectedEdgeId(null);
  }

  function handlePointerMove(event: PointerEvent<SVGSVGElement>) {
    const drag = dragRef.current;
    if (!drag) return;
    const dx = (event.clientX - drag.startX) / transform.scale;
    const dy = (event.clientY - drag.startY) / transform.scale;
    if (drag.kind === 'pan') {
      setTransform((cur) => ({ ...cur, x: drag.origX + dx, y: drag.origY + dy }));
    } else {
      setPositions((cur) => ({
        ...cur,
        [drag.id]: { x: drag.origX + dx, y: drag.origY + dy }
      }));
    }
  }

  function handlePointerUp() {
    dragRef.current = null;
  }

  return (
    <section className="page-stage xlh-graph-stage" aria-label="知识图谱探索">
      <div className="xlh-graph-header">
        <div>
          <h1>游戏知识图谱</h1>
          <p className="xlh-graph-subtitle">
            实时读取 LightRAG × PostgreSQL (Apache AGE) 实体与关系网络 · 当前子图 {nodes.length} 节点 / {edges.length} 关系
            {totalLabels > 0 ? ` · 全库共 ${totalLabels} 个实体` : ''}
            {isTruncated ? '（已按节点上限截断）' : ''}
          </p>
        </div>

        <form className="xlh-graph-controls" onSubmit={handleSearchSubmit}>
          <div className="xlh-graph-search-wrap">
            <input
              type="search"
              value={searchInput}
              placeholder="搜索实体（如 黑神话：悟空、RTX 2060、*）"
              aria-label="搜索图谱实体"
              onFocus={() => setShowSuggestions(true)}
              onBlur={() => setTimeout(() => setShowSuggestions(false), 160)}
              onChange={(e) => setSearchInput(e.target.value)}
            />
            {showSuggestions && labels.length > 0 ? (
              <div className="xlh-graph-suggestions" role="listbox" aria-label="实体候选">
                {labels.slice(0, 12).map((item) => (
                  <button
                    key={item}
                    type="button"
                    role="option"
                    onMouseDown={(e) => {
                      e.preventDefault();
                      setSearchInput(item);
                      setActiveLabel(item);
                      setShowSuggestions(false);
                    }}
                  >
                    {item}
                  </button>
                ))}
              </div>
            ) : null}
          </div>

          <label className="xlh-graph-select">
            <span>跳数</span>
            <select aria-label="探索跳数" value={maxDepth} onChange={(e) => setMaxDepth(Number(e.target.value))}>
              <option value={1}>1 跳</option>
              <option value={2}>2 跳</option>
              <option value={3}>3 跳</option>
            </select>
          </label>

          <label className="xlh-graph-select">
            <span>节点</span>
            <select aria-label="最大节点数" value={maxNodes} onChange={(e) => setMaxNodes(Number(e.target.value))}>
              <option value={30}>30</option>
              <option value={60}>60</option>
              <option value={100}>100</option>
            </select>
          </label>

          <button type="submit" className="primary-btn">查看图谱</button>
        </form>
      </div>

      <div className="xlh-graph-pills" role="toolbar" aria-label="热门游戏图谱快捷入口">
        {QUICK_LABELS.map((item) => (
          <button
            key={item.label}
            type="button"
            className={`xlh-graph-pill ${activeLabel === item.label ? 'active' : ''}`}
            onClick={() => {
              setSearchInput(item.label);
              setActiveLabel(item.label);
            }}
          >
            {item.title}
          </button>
        ))}
      </div>

      {error ? <div className="error-banner" role="alert">{error}</div> : null}

      <div className="xlh-graph-workspace">
        <div className="xlh-graph-canvas-card">
          <div className="xlh-graph-canvas-toolbar">
            <div className="xlh-graph-legend">
              {entityTypesPresent.map((type) => (
                <span key={type} className="xlh-graph-legend-item">
                  <i style={{ background: colorForType(type) }} />
                  {type}
                </span>
              ))}
            </div>
            <div className="xlh-graph-zoom-actions">
              <button
                type="button"
                aria-label="放大"
                onClick={() => setTransform((c) => ({ ...c, scale: Math.min(2.6, c.scale * 1.2) }))}
              >
                +
              </button>
              <button
                type="button"
                aria-label="缩小"
                onClick={() => setTransform((c) => ({ ...c, scale: Math.max(0.45, c.scale * 0.85) }))}
              >
                −
              </button>
              <button type="button" onClick={() => setTransform({ x: 0, y: 0, scale: 1 })}>
                重置视图
              </button>
            </div>
          </div>

          {loading ? (
            <div className="xlh-graph-empty">正在加载知识图谱…</div>
          ) : nodes.length === 0 ? (
            <div className="xlh-graph-empty">
              未找到与「{activeLabel}」匹配的图谱实体，可尝试切换上方热门游戏或选择「全局图谱」。
            </div>
          ) : (
            <svg
              ref={svgRef}
              className="xlh-graph-svg"
              viewBox="0 0 920 600"
              role="img"
              aria-label={`${activeLabel} 知识图谱画布`}
              onWheel={handleCanvasWheel}
              onPointerDown={handleCanvasPointerDown}
              onPointerMove={handlePointerMove}
              onPointerUp={handlePointerUp}
              onPointerLeave={handlePointerUp}
            >
              <g transform={`translate(${transform.x}, ${transform.y}) scale(${transform.scale})`}>
                {edges.map((edge) => {
                  const p1 = positions[edge.source];
                  const p2 = positions[edge.target];
                  if (!p1 || !p2) return null;
                  const isFocused =
                    selectedEdgeId === edge.id ||
                    (activeHighlightId !== null &&
                      (edge.source === activeHighlightId || edge.target === activeHighlightId));
                  const dimmed = activeHighlightId !== null && !isFocused;
                  const midX = (p1.x + p2.x) / 2;
                  const midY = (p1.y + p2.y) / 2;
                  return (
                    <g
                      key={edge.id || `${edge.source}-${edge.target}`}
                      className={`xlh-graph-edge ${isFocused ? 'focused' : ''} ${dimmed ? 'dimmed' : ''}`}
                      onClick={(e) => {
                        e.stopPropagation();
                        setSelectedEdgeId(edge.id);
                        setSelectedNodeId(null);
                      }}
                    >
                      <line x1={p1.x} y1={p1.y} x2={p2.x} y2={p2.y} />
                      {isFocused && edge.keywords ? (
                        <text x={midX} y={midY - 4} textAnchor="middle" className="xlh-graph-edge-label">
                          {edge.keywords.slice(0, 14)}
                        </text>
                      ) : null}
                    </g>
                  );
                })}

                {nodes.map((node) => {
                  const pt = positions[node.id];
                  if (!pt) return null;
                  const deg = degreeById.get(node.id) ?? 1;
                  const r = Math.min(24, 9 + Math.sqrt(deg) * 3.1);
                  const isSelected = selectedNodeId === node.id;
                  const isCenter =
                    activeLabel !== '*' && node.label.toLowerCase() === activeLabel.toLowerCase();
                  const dimmed = activeHighlightId !== null && !neighborSet.has(node.id);
                  return (
                    <g
                      key={node.id}
                      data-graph-node="true"
                      className={`xlh-graph-node ${isSelected ? 'selected' : ''} ${dimmed ? 'dimmed' : ''}`}
                      transform={`translate(${pt.x}, ${pt.y})`}
                      onPointerDown={(e) => handleNodePointerDown(e, node.id)}
                      onMouseEnter={() => setHoveredNodeId(node.id)}
                      onMouseLeave={() => setHoveredNodeId(null)}
                    >
                      <circle
                        r={r}
                        fill={colorForType(node.entityType)}
                        stroke={isSelected || isCenter ? '#0f172a' : '#ffffff'}
                        strokeWidth={isSelected || isCenter ? 3 : 2}
                      />
                      <text y={r + 14} textAnchor="middle" className="xlh-graph-node-label">
                        {node.label.length > 14 ? `${node.label.slice(0, 13)}…` : node.label}
                      </text>
                    </g>
                  );
                })}
              </g>
            </svg>
          )}
        </div>

        <aside className="xlh-graph-inspector" aria-label="图谱节点与关系详情">
          {selectedNode ? (
            <div className="xlh-graph-inspector-body">
              <div className="xlh-graph-inspector-head">
                <span className="xlh-graph-type-badge" style={{ background: colorForType(selectedNode.entityType) }}>
                  {selectedNode.entityType}
                </span>
                <h2>{selectedNode.label}</h2>
              </div>

              <div className="xlh-graph-inspector-actions">
                <button
                  type="button"
                  className="primary-btn"
                  onClick={() => onAskAssistant(`结合知识库详细说明「${selectedNode.label}」的核心信息、关联机制或配置要点`)}
                >
                  问小蓝盒
                </button>
                {activeLabel !== selectedNode.label ? (
                  <button
                    type="button"
                    className="secondary-btn"
                    onClick={() => {
                      setSearchInput(selectedNode.label);
                      setActiveLabel(selectedNode.label);
                    }}
                  >
                    以此为中心展开
                  </button>
                ) : null}
              </div>

              <div className="xlh-graph-section">
                <h3>实体百科描述</h3>
                {selectedNode.descriptions.length === 0 ? (
                  <p className="xlh-graph-muted">暂无详细描述</p>
                ) : (
                  <ul className="xlh-graph-desc-list">
                    {selectedNode.descriptions.map((desc, idx) => (
                      <li key={idx}>{desc}</li>
                    ))}
                  </ul>
                )}
              </div>

              <div className="xlh-graph-section">
                <h3>关联关系（{selectedNodeEdges.length}）</h3>
                {selectedNodeEdges.length === 0 ? (
                  <p className="xlh-graph-muted">当前子图内暂无相连关系</p>
                ) : (
                  <div className="xlh-graph-rel-list">
                    {selectedNodeEdges.map((edge) => {
                      const otherId = edge.source === selectedNode.id ? edge.target : edge.source;
                      const other = nodeById.get(otherId);
                      return (
                        <button
                          key={edge.id || `${edge.source}-${edge.target}`}
                          type="button"
                          className="xlh-graph-rel-item"
                          onClick={() => {
                            setSelectedNodeId(otherId);
                            setSelectedEdgeId(null);
                          }}
                        >
                          <div className="xlh-graph-rel-top">
                            <strong>{other?.label ?? otherId}</strong>
                            {edge.keywords ? <span>{edge.keywords}</span> : null}
                          </div>
                          {edge.description ? <p>{edge.description}</p> : null}
                        </button>
                      );
                    })}
                  </div>
                )}
              </div>
            </div>
          ) : selectedEdge ? (
            <div className="xlh-graph-inspector-body">
              <div className="xlh-graph-inspector-head">
                <span className="xlh-graph-type-badge" style={{ background: '#0f172a' }}>关系边</span>
                <h2>
                  {nodeById.get(selectedEdge.source)?.label ?? selectedEdge.source} →{' '}
                  {nodeById.get(selectedEdge.target)?.label ?? selectedEdge.target}
                </h2>
              </div>
              {selectedEdge.keywords ? (
                <div className="xlh-graph-section">
                  <h3>关系关键词</h3>
                  <p>{selectedEdge.keywords}</p>
                </div>
              ) : null}
              <div className="xlh-graph-section">
                <h3>关系说明</h3>
                <p>{selectedEdge.description || '暂无关系描述'}</p>
              </div>
            </div>
          ) : (
            <div className="xlh-graph-empty">点击左侧任意节点或连线，查看实体百科与关联关系。</div>
          )}
        </aside>
      </div>
    </section>
  );
}

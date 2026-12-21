import { FormEvent, useCallback, useEffect, useId, useMemo, useRef, useState } from 'react';
import Graph from 'graphology';
import forceAtlas2 from 'graphology-layout-forceatlas2';
import noverlap from 'graphology-layout-noverlap';
import type Sigma from 'sigma';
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

type NodeAttrs = {
  x: number;
  y: number;
  size: number;
  color: string;
  label: string;
  entityType: string;
  description: string;
  degree: number;
};

type EdgeAttrs = {
  size: number;
  color: string;
  label: string;
  description: string;
  keywords: string;
  weight: number;
  rawId: string;
};

const DEFAULT_GLOBAL_NODES = 150;

const TYPE_COLORS: Record<string, string> = {
  content: '#2563eb',
  organization: '#7c3aed',
  person: '#db2777',
  artifact: '#0891b2',
  event: '#ea580c',
  location: '#16a34a',
  category: '#ca8a04',
  concept: '#475569',
  data: '#0d9488',
  method: '#4f46e5',
  creature: '#be123c'
};

const TYPE_LABELS: Record<string, string> = {
  content: '作品/内容',
  organization: '组织/厂商',
  person: '人物/角色',
  artifact: '道具/载体',
  event: '事件/版本',
  location: '地点/区域',
  category: '品类/标签',
  concept: '概念/机制',
  data: '数据/指标',
  method: '玩法/系统',
  creature: '生物/敌人'
};

function normalizeType(entityType: string): string {
  const key = (entityType || '').toLowerCase().trim();
  return key || 'concept';
}

function colorForType(entityType: string): string {
  return TYPE_COLORS[normalizeType(entityType)] ?? '#3b82f6';
}

function displayType(entityType: string): string {
  const key = normalizeType(entityType);
  return TYPE_LABELS[key] ? `${TYPE_LABELS[key]} (${key})` : key;
}

function hashSeed(input: string): number {
  let h = 2166136261;
  for (let i = 0; i < input.length; i += 1) {
    h ^= input.charCodeAt(i);
    h = Math.imul(h, 16777619);
  }
  return Math.abs(h);
}

function supportsWebGL2(): boolean {
  if (typeof document === 'undefined') return false;
  try {
    const canvas = document.createElement('canvas');
    const gl = canvas.getContext('webgl2');
    return Boolean(gl);
  } catch {
    return false;
  }
}

function buildGraphologyGraph(
  nodes: KnowledgeGraphNode[],
  edges: KnowledgeGraphEdge[],
  centerLabel: string
): Graph<NodeAttrs, EdgeAttrs> {
  const graph = new Graph<NodeAttrs, EdgeAttrs>({ multi: false, type: 'undirected' });
  const degreeMap = new Map<string, number>();

  for (const edge of edges) {
    if (edge.source === edge.target) continue;
    degreeMap.set(edge.source, (degreeMap.get(edge.source) ?? 0) + 1);
    degreeMap.set(edge.target, (degreeMap.get(edge.target) ?? 0) + 1);
  }

  const count = Math.max(nodes.length, 1);
  const spread = Math.sqrt(count) * 14;

  nodes.forEach((node, idx) => {
    if (graph.hasNode(node.id)) return;
    const degree = degreeMap.get(node.id) ?? 0;
    const isCenter = centerLabel !== '*' && node.label.toLowerCase() === centerLabel.toLowerCase();
    const angle = (2 * Math.PI * idx) / count + (hashSeed(node.id) % 19) * 0.015;
    const radius = isCenter ? 0 : spread * (0.28 + ((hashSeed(node.label) % 100) / 100) * 0.72);
    const size = isCenter
      ? Math.max(18, Math.min(24, 12 + Math.sqrt(degree) * 2.4))
      : Math.max(6, Math.min(20, 5.5 + Math.sqrt(degree) * 2.2));

    graph.addNode(node.id, {
      x: Math.cos(angle) * radius,
      y: Math.sin(angle) * radius,
      size,
      color: colorForType(node.entityType),
      label: node.label || node.id,
      entityType: normalizeType(node.entityType),
      description: (node.descriptions ?? []).join('\n\n'),
      degree
    });
  });

  edges.forEach((edge, idx) => {
    if (edge.source === edge.target) return;
    if (!graph.hasNode(edge.source) || !graph.hasNode(edge.target)) return;
    if (graph.hasEdge(edge.source, edge.target)) return;
    const weight = edge.weight > 0 ? edge.weight : 1;
    graph.addEdgeWithKey(edge.id || `edge-${idx}`, edge.source, edge.target, {
      size: Math.max(0.9, Math.min(2.6, 0.8 + Math.log1p(weight) * 0.45)),
      color: '#cbd5e1',
      label: edge.keywords || '',
      description: edge.description || '',
      keywords: edge.keywords || '',
      weight,
      rawId: edge.id || `edge-${idx}`
    });
  });

  if (graph.order > 1) {
    const inferred = forceAtlas2.inferSettings(graph.order);
    const iterations = graph.order > 300 ? 120 : graph.order > 100 ? 160 : 200;
    forceAtlas2.assign(graph, {
      iterations,
      settings: {
        ...inferred,
        adjustSizes: true,
        gravity: graph.order > 200 ? 0.8 : 0.45,
        scalingRatio: graph.order > 200 ? 14 : 26,
        strongGravityMode: false,
        barnesHutOptimize: graph.order > 100,
        barnesHutTheta: 0.6,
        slowDown: 1.5
      }
    });
    noverlap.assign(graph, {
      maxIterations: 100,
      settings: {
        margin: 14,
        ratio: 1.25,
        expansion: 1.15
      }
    });
  }

  return graph;
}

function GraphSearchInput({
  value,
  onChange,
  onPick
}: {
  value: string;
  onChange: (v: string) => void;
  onPick: (v: string) => void;
}) {
  const [suggestions, setSuggestions] = useState<string[]>([]);
  const [isOpen, setIsOpen] = useState(false);
  const [activeIndex, setActiveIndex] = useState(-1);

  const listboxId = useId();
  const [composing, setComposing] = useState(false);
  const query = value.trim();
  const isListVisible = isOpen && suggestions.length > 0;
  const activeOptionId = isListVisible && activeIndex >= 0 ? `${listboxId}-option-${activeIndex}` : undefined;

  useEffect(() => {
    setSuggestions([]);
    setActiveIndex(-1);
    if (!isOpen || composing || !query || query === '*') return;
    const controller = new AbortController();
    const timer = window.setTimeout(async () => {
      try {
        const { items } = await fetchKnowledgeGraphLabels(query, 24, controller.signal);
        if (!controller.signal.aborted) setSuggestions(items ?? []);
      } catch {
        // Suggestions are optional. Manual lookup still works.
        if (!controller.signal.aborted) setSuggestions([]);
      }
    }, 160);
    return () => {
      window.clearTimeout(timer);
      controller.abort();
    };
  }, [query, isOpen, composing]);

  useEffect(() => {
    if (activeOptionId) document.getElementById(activeOptionId)?.scrollIntoView?.({ block: 'nearest' });
  }, [activeOptionId]);

  function handleOptionClick(item: string) {
    setIsOpen(false);
    onPick(item);
  }

  function handleKeyDown(event: React.KeyboardEvent<HTMLInputElement>) {
    if (composing || event.nativeEvent.isComposing || event.keyCode === 229) return;
    if (event.key === 'Escape') {
      event.preventDefault();
      setIsOpen(false);
    } else if (event.key === 'ArrowDown' && !isOpen && query && query !== '*') {
      event.preventDefault();
      setIsOpen(true);
    } else if (isListVisible && (event.key === 'ArrowDown' || event.key === 'ArrowUp')) {
      event.preventDefault();
      const last = suggestions.length - 1;
      setActiveIndex(event.key === 'ArrowDown'
        ? (activeIndex + 1) % suggestions.length
        : activeIndex <= 0 ? last : activeIndex - 1);
    } else if (event.key === 'Enter') {
      if (event.repeat || (isListVisible && activeIndex >= 0)) {
        event.preventDefault();
        if (!event.repeat) handleOptionClick(suggestions[activeIndex]);
      } else {
        setIsOpen(false);
      }
    }
  }

  return (
    <div
      className="xlh-kg-search-input-wrap"
      onBlur={(event) => {
        if (!event.currentTarget.contains(event.relatedTarget)) setIsOpen(false);
      }}
    >
      <input
        type="text"
        role="combobox"
        aria-label="实体搜索"
        aria-autocomplete="list"
        aria-expanded={isListVisible}
        aria-controls={isListVisible ? listboxId : undefined}
        aria-activedescendant={activeOptionId}
        autoComplete="off"
        value={value}
        onFocus={() => setIsOpen(true)}
        onClick={() => setIsOpen(true)}
        onChange={(event) => {
          onChange(event.target.value);
          setIsOpen(true);
        }}
        onKeyDown={handleKeyDown}
        onCompositionStart={() => setComposing(true)}
        onCompositionEnd={() => setComposing(false)}
        placeholder="搜索实体（如 黑神话：悟空、魂系）..."
      />
      {isListVisible && (
        <div id={listboxId} className="xlh-kg-suggestions" role="listbox" aria-label="实体搜索建议">
          {suggestions.map((item, index) => {
            const isActive = index === activeIndex;
            return (
              <button
                key={`${index}-${item}`}
                id={`${listboxId}-option-${index}`}
                type="button"
                role="option"
                aria-selected={isActive}
                tabIndex={-1}
                onPointerDown={(event) => event.preventDefault()}
                onClick={() => handleOptionClick(item)}
              >
                {item}
              </button>
            );
          })}
        </div>
      )}
    </div>
  );
}

export function KnowledgeGraphPage({
  initialLabel,
  onInitialLabelConsumed,
  onAskAssistant
}: KnowledgeGraphPageProps) {
  const [activeLabel, setActiveLabel] = useState(initialLabel?.trim() || '*');
  const [searchInput, setSearchInput] = useState(activeLabel === '*' ? '' : activeLabel);
  const [maxDepth, setMaxDepth] = useState(2);
  const [maxNodes, setMaxNodes] = useState(
    initialLabel?.trim() && initialLabel.trim() !== '*' ? 80 : DEFAULT_GLOBAL_NODES
  );
  const [nodes, setNodes] = useState<KnowledgeGraphNode[]>([]);
  const [edges, setEdges] = useState<KnowledgeGraphEdge[]>([]);
  const [isTruncated, setIsTruncated] = useState(false);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const [selectedNodeId, setSelectedNodeId] = useState<string | null>(null);
  const [selectedEdgeId, setSelectedEdgeId] = useState<string | null>(null);
  const [hiddenTypes, setHiddenTypes] = useState<Set<string>>(() => new Set());
  const [showLegend, setShowLegend] = useState(false);
  const [layoutRunning, setLayoutRunning] = useState(false);
  const [isFullscreen, setIsFullscreen] = useState(false);
  const [webglReady, setWebglReady] = useState<boolean>(() => supportsWebGL2());

  const stageRef = useRef<HTMLDivElement | null>(null);
  const containerRef = useRef<HTMLDivElement | null>(null);
  const sigmaRef = useRef<Sigma<NodeAttrs, EdgeAttrs> | null>(null);
  const graphRef = useRef<Graph<NodeAttrs, EdgeAttrs> | null>(null);
  const layoutRafRef = useRef<number | null>(null);

  const hoveredNodeRef = useRef<string | null>(null);
  const selectedNodeIdRef = useRef<string | null>(null);
  const selectedEdgeIdRef = useRef<string | null>(null);
  const hiddenTypesRef = useRef<Set<string>>(hiddenTypes);

  selectedNodeIdRef.current = selectedNodeId;
  selectedEdgeIdRef.current = selectedEdgeId;
  hiddenTypesRef.current = hiddenTypes;

  const nodeMap = useMemo(() => {
    const map = new Map<string, KnowledgeGraphNode>();
    for (const node of nodes) {
      map.set(node.id, node);
    }
    return map;
  }, [nodes]);

  const edgeMap = useMemo(() => {
    const map = new Map<string, KnowledgeGraphEdge>();
    edges.forEach((edge, idx) => {
      map.set(edge.id || `edge-${idx}`, edge);
    });
    return map;
  }, [edges]);

  const typeStats = useMemo(() => {
    const counts = new Map<string, number>();
    for (const node of nodes) {
      const key = normalizeType(node.entityType);
      counts.set(key, (counts.get(key) ?? 0) + 1);
    }
    return Array.from(counts.entries()).sort((a, b) => b[1] - a[1]);
  }, [nodes]);

  const loadGraph = useCallback(async (label: string, depth: number, limit: number, signal?: AbortSignal) => {
    setLoading(true);
    setError(null);
    setLayoutRunning(false);
    try {
      const snapshot = await fetchKnowledgeGraph(label, depth, limit, signal);
      setNodes(snapshot.nodes ?? []);
      setEdges(snapshot.edges ?? []);
      setIsTruncated(Boolean(snapshot.isTruncated));
      setSelectedEdgeId(null);
      setHiddenTypes(new Set());
      if (label !== '*') {
        const matched = (snapshot.nodes ?? []).find(
          (item) => item.label.toLowerCase() === label.toLowerCase()
        );
        setSelectedNodeId(matched?.id ?? null);
      } else {
        setSelectedNodeId(null);
      }
    } catch (err) {
      if ((err as Error).name === 'AbortError') return;
      setError((err as Error).message || '知识图谱加载失败');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    if (!initialLabel) return;
    const trimmed = initialLabel.trim();
    if (!trimmed) return;
    setActiveLabel(trimmed);
    setSearchInput(trimmed === '*' ? '' : trimmed);
    if (trimmed !== '*') {
      setMaxNodes(120);
    }
    onInitialLabelConsumed?.();
  }, [initialLabel, onInitialLabelConsumed]);

  useEffect(() => {
    const controller = new AbortController();
    void loadGraph(activeLabel, maxDepth, maxNodes, controller.signal);
    return () => controller.abort();
  }, [activeLabel, maxDepth, maxNodes, loadGraph]);

  // Mount & update Sigma.js WebGL renderer whenever nodes/edges change.
  useEffect(() => {
    const container = containerRef.current;
    if (!container) return;

    if (layoutRafRef.current !== null) {
      window.cancelAnimationFrame(layoutRafRef.current);
      layoutRafRef.current = null;
    }
    if (sigmaRef.current) {
      sigmaRef.current.kill();
      sigmaRef.current = null;
    }

    const graph = buildGraphologyGraph(nodes, edges, activeLabel);
    graphRef.current = graph;

    if (!supportsWebGL2() || nodes.length === 0) {
      setWebglReady(supportsWebGL2());
      return;
    }

    let cancelled = false;
    let sigma: Sigma<NodeAttrs, EdgeAttrs> | null = null;

    void (async () => {
      try {
        const { default: SigmaCtor } = await import('sigma');
        if (cancelled || !containerRef.current) return;
        sigma = new SigmaCtor<NodeAttrs, EdgeAttrs>(graph, containerRef.current, {
          settings: {
            renderLabels: true,
            renderEdgeLabels: false,
            hideEdgesOnMove: true,
            enableEdgeEvents: true,
            enableNodeDrag: true,
            labelDensity: 0.06,
            labelGridCellSize: 72,
            labelRenderedSizeThreshold: 11,
            minCameraRatio: 0.04,
            maxCameraRatio: 8,
            stagePadding: 64,
            zoomDuration: 180,
            zoomingRatio: 1.45,
            allowInvalidContainer: true
          },
          nodeReducer: (nodeKey, data, attrs) => {
            if (hiddenTypesRef.current.has(attrs.entityType)) {
              return { visibility: 'hidden' };
            }
            const focusId = hoveredNodeRef.current ?? selectedNodeIdRef.current;
            if (!focusId || !graph.hasNode(focusId)) {
              return data;
            }
            if (nodeKey === focusId) {
              return {
                ...data,
                size: data.size * 1.22,
                zIndex: 20,
                highlighted: true,
                labelVisibility: 'visible',
                backdropVisibility: 'visible'
              };
            }
            if (graph.areNeighbors(focusId, nodeKey)) {
              return {
                ...data,
                zIndex: 10,
                opacity: 1,
                labelVisibility: 'auto'
              };
            }
            return {
              ...data,
              color: '#e2e8f0',
              opacity: 0.22,
              zIndex: 0,
              labelVisibility: 'hidden'
            };
          },
          edgeReducer: (edgeKey, data, _attrs) => {
            const [source, target] = graph.extremities(edgeKey);
            const sourceType = graph.getNodeAttribute(source, 'entityType');
            const targetType = graph.getNodeAttribute(target, 'entityType');
            if (hiddenTypesRef.current.has(sourceType) || hiddenTypesRef.current.has(targetType)) {
              return { visibility: 'hidden' };
            }
            if (selectedEdgeIdRef.current === edgeKey) {
              return {
                ...data,
                color: '#1d4ed8',
                size: 3,
                opacity: 1,
                zIndex: 15,
                labelVisibility: 'visible'
              };
            }
            const focusId = hoveredNodeRef.current ?? selectedNodeIdRef.current;
            if (!focusId || !graph.hasNode(focusId)) {
              return data;
            }
            if (source === focusId || target === focusId) {
              return {
                ...data,
                color: '#2563eb',
                size: 2.1,
                opacity: 0.92,
                zIndex: 10
              };
            }
            return {
              ...data,
              color: '#e2e8f0',
              opacity: 0.06,
              zIndex: 0
            };
          }
        });
      } catch {
        if (!cancelled) setWebglReady(false);
        return;
      }

      if (cancelled || !sigma) {
        sigma?.kill();
        return;
      }

      const activeSigma = sigma;
      setWebglReady(true);
      sigmaRef.current = activeSigma;

      activeSigma.on('clickNode', ({ node }) => {
        setSelectedNodeId(node);
        setSelectedEdgeId(null);
      });

      activeSigma.on('doubleClickNode', ({ node, preventSigmaDefault }) => {
        preventSigmaDefault();
        const target = graph.getNodeAttribute(node, 'label');
        if (target) {
          setActiveLabel(target);
          setSearchInput(target);
          setMaxNodes((prev) => (prev > 150 ? 120 : prev));
        }
      });

      activeSigma.on('clickEdge', ({ edge }) => {
        setSelectedEdgeId(edge);
        setSelectedNodeId(null);
      });

      activeSigma.on('clickStage', () => {
        setSelectedNodeId(null);
        setSelectedEdgeId(null);
      });

      activeSigma.on('enterNode', ({ node }) => {
        hoveredNodeRef.current = node;
        if (containerRef.current) containerRef.current.style.cursor = 'pointer';
        activeSigma.scheduleRefresh({ skipIndexation: true });
      });

      activeSigma.on('leaveNode', () => {
        hoveredNodeRef.current = null;
        if (containerRef.current) containerRef.current.style.cursor = 'grab';
        activeSigma.scheduleRefresh({ skipIndexation: true });
      });
    })();

    return () => {
      cancelled = true;
      if (layoutRafRef.current !== null) {
        window.cancelAnimationFrame(layoutRafRef.current);
        layoutRafRef.current = null;
      }
      if (sigma) {
        sigma.kill();
      }
      if (sigmaRef.current === sigma) {
        sigmaRef.current = null;
      }
    };
  }, [nodes, edges, activeLabel]);

  // Refresh reducers when selection or hidden types change.
  useEffect(() => {
    sigmaRef.current?.scheduleRefresh({ skipIndexation: true });
  }, [selectedNodeId, selectedEdgeId, hiddenTypes]);

  // Optional live ForceAtlas2 layout loop (Play / Pause).
  useEffect(() => {
    if (!layoutRunning) {
      if (layoutRafRef.current !== null) {
        window.cancelAnimationFrame(layoutRafRef.current);
        layoutRafRef.current = null;
      }
      return;
    }
    const graph = graphRef.current;
    const sigma = sigmaRef.current;
    if (!graph || !sigma || graph.order < 2) {
      setLayoutRunning(false);
      return;
    }

    let steps = 0;
    const maxLiveSteps = 220;
    const settings = {
      ...forceAtlas2.inferSettings(graph),
      gravity: 1,
      scalingRatio: graph.order > 200 ? 6 : 10,
      barnesHutOptimize: graph.order > 100,
      slowDown: 3
    };

    const tick = () => {
      if (!sigmaRef.current || !graphRef.current) return;
      forceAtlas2.assign(graphRef.current, { iterations: 2, settings });
      sigmaRef.current.refresh();
      steps += 1;
      if (steps < maxLiveSteps) {
        layoutRafRef.current = window.requestAnimationFrame(tick);
      } else {
        setLayoutRunning(false);
      }
    };

    layoutRafRef.current = window.requestAnimationFrame(tick);
    return () => {
      if (layoutRafRef.current !== null) {
        window.cancelAnimationFrame(layoutRafRef.current);
        layoutRafRef.current = null;
      }
    };
  }, [layoutRunning]);

  useEffect(() => {
    const onFullscreenChange = () => {
      setIsFullscreen(Boolean(document.fullscreenElement));
      window.setTimeout(() => sigmaRef.current?.resize(true), 80);
    };
    document.addEventListener('fullscreenchange', onFullscreenChange);
    return () => document.removeEventListener('fullscreenchange', onFullscreenChange);
  }, []);

  const selectedNode = selectedNodeId ? nodeMap.get(selectedNodeId) ?? null : null;
  const selectedEdge = selectedEdgeId ? edgeMap.get(selectedEdgeId) ?? null : null;

  const selectedNeighbors = useMemo(() => {
    if (!selectedNode) return [];
    const list: Array<{ edge: KnowledgeGraphEdge; peer: KnowledgeGraphNode }> = [];
    for (const edge of edges) {
      if (edge.source === selectedNode.id) {
        const peer = nodeMap.get(edge.target);
        if (peer) list.push({ edge, peer });
      } else if (edge.target === selectedNode.id) {
        const peer = nodeMap.get(edge.source);
        if (peer) list.push({ edge, peer });
      }
    }
    return list;
  }, [selectedNode, edges, nodeMap]);

  function focusNodeInCamera(nodeId: string) {
    setSelectedNodeId(nodeId);
    setSelectedEdgeId(null);
    const sigma = sigmaRef.current;
    if (!sigma) return;
    const displayData = sigma.getNodeDisplayData(nodeId);
    if (!displayData) return;
    const camera = sigma.getCamera();
    void camera.animate(
      {
        x: displayData.x,
        y: displayData.y,
        ratio: Math.min(camera.ratio, 0.32)
      },
      { duration: 360 }
    );
  }

  function handleZoomIn() {
    void sigmaRef.current?.getCamera().zoomIn({ factor: 1.45, duration: 220 });
  }

  function handleZoomOut() {
    void sigmaRef.current?.getCamera().zoomOut({ factor: 1.45, duration: 220 });
  }

  function handleFitView() {
    void sigmaRef.current?.getCamera().reset({ duration: 280 });
  }

  function handleNoverlap() {
    const graph = graphRef.current;
    const sigma = sigmaRef.current;
    if (!graph || !sigma || graph.order < 2) return;
    setLayoutRunning(false);
    noverlap.assign(graph, {
      maxIterations: 80,
      settings: { margin: 10, ratio: 1.15, expansion: 1.1 }
    });
    sigma.refresh();
  }

  function handleToggleFullscreen() {
    const el = stageRef.current;
    if (!el) return;
    if (!document.fullscreenElement) {
      void el.requestFullscreen?.();
    } else {
      void document.exitFullscreen?.();
    }
  }

  function handleToggleType(entityType: string) {
    setHiddenTypes((prev) => {
      const next = new Set(prev);
      if (next.has(entityType)) {
        next.delete(entityType);
      } else {
        next.add(entityType);
      }
      return next;
    });
  }

  function handleSearchSubmit(event: FormEvent) {
    event.preventDefault();
    const next = searchInput.trim() || '*';
    if (next === '*') return handlePickLabel('*');
    // If the searched entity is already in the current graph, fly camera directly to it.
    const inCurrent = nodes.find((n) => n.label.toLowerCase() === next.toLowerCase());
    if (inCurrent && sigmaRef.current) {
      focusNodeInCamera(inCurrent.id);
      return;
    }
    setActiveLabel(next);
  }

  function handlePickLabel(label: string) {
    setSearchInput(label === '*' ? '' : label);
    setActiveLabel(label);
    if (label === '*') {
      setSelectedNodeId(null);
      setSelectedEdgeId(null);
      if (activeLabel === '*') handleFitView();
      setMaxNodes((prev) => (prev < DEFAULT_GLOBAL_NODES ? DEFAULT_GLOBAL_NODES : prev));
    } else {
      setMaxNodes((prev) => (prev > 150 ? 120 : prev));
    }
  }

  return (
    <section
      ref={stageRef}
      className={`xlh-kg-stage${isFullscreen ? ' fullscreen' : ''}`}
      aria-label="知识图谱"
    >
      {/* Full-viewport Sigma.js WebGL Canvas */}
      <div className="xlh-kg-canvas-host" ref={containerRef} data-testid="kg-sigma-container" />

      {/* Loading / Error / Empty Overlays */}
      {loading && (
        <div className="xlh-kg-overlay-status" role="status">
          <span className="xlh-kg-spinner" />
          正在加载 LightRAG 知识图谱并执行 ForceAtlas2 布局...
        </div>
      )}

      {!loading && error && (
        <div className="xlh-kg-overlay-status error" role="alert">
          {error}
        </div>
      )}

      {!loading && !error && nodes.length === 0 && (
        <div className="xlh-kg-overlay-status">
          未找到实体「{activeLabel}」的关联图谱，请切换其他游戏或选择「全局视图」。
        </div>
      )}

      {/* Accessible Non-WebGL Fallback List (for headless/jsdom tests or unsupported GPUs) */}
      {!loading && !error && nodes.length > 0 && !webglReady && (
        <div className="xlh-kg-fallback" data-testid="kg-fallback-list">
          <p className="xlh-kg-fallback-hint">
            当前环境未启用 WebGL2，已切换为实体清单视图（共 {nodes.length} 个实体 · {edges.length} 条关系）：
          </p>
          <div className="xlh-kg-fallback-chips">
            {nodes.slice(0, 60).map((node) => (
              <button
                key={node.id}
                type="button"
                className={`xlh-kg-fallback-chip${selectedNodeId === node.id ? ' active' : ''}`}
                onClick={() => {
                  setSelectedNodeId(node.id);
                  setSelectedEdgeId(null);
                }}
              >
                <i style={{ backgroundColor: colorForType(node.entityType) }} />
                {node.label}
              </button>
            ))}
          </div>
        </div>
      )}

      {/* Top-Left Floating Glassmorphism Control Bar */}
      <div className="xlh-kg-float-top-left">
        <form className="xlh-kg-search-bar" onSubmit={handleSearchSubmit}>
          <GraphSearchInput value={searchInput} onChange={setSearchInput} onPick={handlePickLabel} />

          <label className="xlh-kg-select" aria-label="跳数">
            <span>跳数</span>
            <select value={maxDepth} onChange={(event) => setMaxDepth(Number(event.target.value))}>
              <option value={1}>1 跳</option>
              <option value={2}>2 跳</option>
              <option value={3}>3 跳</option>
            </select>
          </label>

          <label className="xlh-kg-select" aria-label="节点上限">
            <span>上限</span>
            <select value={maxNodes} onChange={(event) => setMaxNodes(Number(event.target.value))}>
              <option value={60}>60</option>
              <option value={150}>150</option>
              <option value={300}>300</option>
              <option value={600}>600</option>
              <option value={1000}>1000</option>
            </select>
          </label>

          <button type="submit" className="xlh-kg-submit-btn">
            定位
          </button>
          <button type="button" className="xlh-kg-global-btn" onClick={() => handlePickLabel('*')}>
            全局视图
          </button>
        </form>
      </div>

      {/* Top-Right Compact Metrics Pill (only shown when Inspector is closed, never overlaps) */}
      {!selectedNode && !selectedEdge && (
        <div className="xlh-kg-float-top-right">
          <div className="xlh-kg-metrics-pill">
            <strong>{nodes.length}</strong> 实体 · <strong>{edges.length}</strong> 关系
            {isTruncated && <span className="xlh-kg-truncated-tag">已截断</span>}
          </div>
        </div>
      )}

      {/* Bottom-Left Vertical LightRAG-Style Control Dock + Collapsible Legend Popover */}
      <div className="xlh-kg-float-bottom-left">
        {showLegend && typeStats.length > 0 && (
          <div className="xlh-kg-legend-popover" aria-label="实体类型筛选">
            <div className="xlh-kg-legend-popover-head">
              <span>图例筛选</span>
              <button type="button" onClick={() => setShowLegend(false)} aria-label="关闭图例">
                ×
              </button>
            </div>
            <div className="xlh-kg-legend-list">
              {typeStats.map(([entityType, count]) => {
                const hidden = hiddenTypes.has(entityType);
                return (
                  <button
                    key={entityType}
                    type="button"
                    className={`xlh-kg-legend-chip${hidden ? ' muted' : ''}`}
                    onClick={() => handleToggleType(entityType)}
                    title={hidden ? '点击显示该类型' : '点击隐藏该类型'}
                  >
                    <i style={{ backgroundColor: colorForType(entityType) }} />
                    <span>{TYPE_LABELS[entityType] ?? entityType}</span>
                    <em>{count}</em>
                  </button>
                );
              })}
            </div>
          </div>
        )}

        <div className="xlh-kg-dock" role="toolbar" aria-label="图谱画布控制">
          <button type="button" onClick={handleZoomIn} title="放大 (+)" aria-label="放大">
            +
          </button>
          <button type="button" onClick={handleZoomOut} title="缩小 (-)" aria-label="缩小">
            −
          </button>
          <button type="button" onClick={handleFitView} title="适配画布" aria-label="适配画布">
            适配
          </button>
          <span className="xlh-kg-dock-sep" />
          <button
            type="button"
            className={layoutRunning ? 'active' : ''}
            onClick={() => setLayoutRunning((prev) => !prev)}
            title="运行/暂停 ForceAtlas2 实时力导向"
          >
            {layoutRunning ? '暂停' : '力导向'}
          </button>
          <button type="button" onClick={handleNoverlap} title="防节点重叠微调">
            防重叠
          </button>
          <button
            type="button"
            className={showLegend ? 'active' : ''}
            onClick={() => setShowLegend((prev) => !prev)}
            title="显示/隐藏实体类型图例"
          >
            图例
          </button>
          <button type="button" onClick={handleToggleFullscreen} title="全屏切换">
            {isFullscreen ? '退出' : '全屏'}
          </button>
        </div>
        <div className="xlh-kg-hint-pill">
          滚轮以指针为中心缩放 · 拖拽画布或节点 · 双击节点深入
        </div>
      </div>

      {/* Right Floating Glassmorphism Inspector Drawer */}
      {(selectedNode || selectedEdge) && (
        <aside className="xlh-kg-inspector" aria-label="实体与关系详情">
          <button
            type="button"
            className="xlh-kg-inspector-close"
            aria-label="关闭详情"
            onClick={() => {
              setSelectedNodeId(null);
              setSelectedEdgeId(null);
            }}
          >
            ×
          </button>

          {selectedNode && (
            <>
              <div className="xlh-kg-inspector-head">
                <span
                  className="xlh-kg-type-badge"
                  style={{ backgroundColor: colorForType(selectedNode.entityType) }}
                >
                  {displayType(selectedNode.entityType)}
                </span>
                <span className="xlh-kg-degree-tag">{selectedNeighbors.length} 条关联</span>
              </div>
              <h2>{selectedNode.label}</h2>
              <p className="xlh-kg-inspector-desc">
                {(selectedNode.descriptions ?? []).filter(Boolean).join('\n\n') ||
                  '该实体暂未提供详细摘要。'}
              </p>

              <div className="xlh-kg-inspector-actions">
                <button
                  type="button"
                  className="xlh-kg-primary-btn"
                  onClick={() =>
                    onAskAssistant(`基于站内知识库和图谱关系，帮我详细介绍「${selectedNode.label}」的核心特点、玩法关联和值得关注的内容。`)
                  }
                >
                  问小蓝盒
                </button>
                <button
                  type="button"
                  className="xlh-kg-secondary-btn"
                  onClick={() => handlePickLabel(selectedNode.label)}
                >
                  以此为中心展开
                </button>
              </div>

              {selectedNeighbors.length > 0 && (
                <div className="xlh-kg-neighbors">
                  <h3>关联实体（{selectedNeighbors.length}）</h3>
                  <ul>
                    {selectedNeighbors.slice(0, 24).map(({ edge, peer }) => (
                      <li key={`${edge.id}-${peer.id}`}>
                        <button
                          type="button"
                          className="xlh-kg-neighbor-btn"
                          onClick={() => focusNodeInCamera(peer.id)}
                        >
                          <span className="xlh-kg-neighbor-title">
                            <i style={{ backgroundColor: colorForType(peer.entityType) }} />
                            {peer.label}
                          </span>
                          {(edge.description || edge.keywords) && (
                            <span className="xlh-kg-neighbor-rel">
                              {edge.description || edge.keywords}
                            </span>
                          )}
                        </button>
                      </li>
                    ))}
                  </ul>
                </div>
              )}
            </>
          )}

          {!selectedNode && selectedEdge && (
            <>
              <div className="xlh-kg-inspector-head">
                <span className="xlh-kg-type-badge" style={{ backgroundColor: '#2563eb' }}>
                  实体关系
                </span>
                <span className="xlh-kg-degree-tag">权重 {selectedEdge.weight || 1}</span>
              </div>
              <h2>
                {nodeMap.get(selectedEdge.source)?.label ?? selectedEdge.source} ↔{' '}
                {nodeMap.get(selectedEdge.target)?.label ?? selectedEdge.target}
              </h2>
              {selectedEdge.keywords && (
                <div className="xlh-kg-edge-keywords">{selectedEdge.keywords}</div>
              )}
              <p className="xlh-kg-inspector-desc">
                {selectedEdge.description || '暂无关系描述。'}
              </p>
              <div className="xlh-kg-inspector-actions">
                <button
                  type="button"
                  className="xlh-kg-secondary-btn"
                  onClick={() => focusNodeInCamera(selectedEdge.source)}
                >
                  聚焦起点
                </button>
                <button
                  type="button"
                  className="xlh-kg-secondary-btn"
                  onClick={() => focusNodeInCamera(selectedEdge.target)}
                >
                  聚焦终点
                </button>
              </div>
            </>
          )}
        </aside>
      )}
    </section>
  );
}

export default KnowledgeGraphPage;

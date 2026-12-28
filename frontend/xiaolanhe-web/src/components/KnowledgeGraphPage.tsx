import { FormEvent, useCallback, useEffect, useId, useMemo, useRef, useState } from 'react';
import Graph from 'graphology';
import forceAtlas2 from 'graphology-layout-forceatlas2';
import noverlap from 'graphology-layout-noverlap';
import type Sigma from 'sigma';
import {
  fetchKnowledgeGraph,
  fetchKnowledgeGraphLabels,
  Game,
  KnowledgeGraphEdge,
  KnowledgeGraphNode,
  listAllGames
} from '../lib/api';

type KnowledgeGraphPageProps = {
  initialLabel?: string;
  initialGameCode?: string;
  initialGameName?: string;
  onInitialLabelConsumed?: () => void;
  onAskAssistant: (prompt: string) => void;
};

export type NodeAttrs = {
  x: number;
  y: number;
  size: number;
  color: string;
  label: string;
  entityType: string;
  description: string;
  degree: number;
};

export type EdgeAttrs = {
  size: number;
  color: string;
  label: string;
  description: string;
  keywords: string;
  weight: number;
  rawId: string;
  isHistorical: boolean;
  validAt: string;
  invalidAt: string;
  historicalParallelCount: number;
};

const DEFAULT_GLOBAL_NODES = 150;

export const HISTORICAL_EDGE_COLOR = '#d97706';
export const HISTORICAL_EDGE_SELECTED_COLOR = '#b45309';

// Graphiti 7+1 canonical types (WCAG AA contrast against #ffffff badge text),
// plus legacy keys retained as fallbacks for older fixtures.
export const TYPE_COLORS: Record<string, string> = {
  game: '#1d4ed8',
  character: '#be185d',
  skill: '#6d28d9',
  item: '#0e7490',
  mechanic: '#4338ca',
  quest: '#15803d',
  patch: '#c2410c',
  entity: '#475569',
  content: '#1d4ed8',
  organization: '#6d28d9',
  person: '#be185d',
  artifact: '#0e7490',
  event: '#c2410c',
  location: '#15803d',
  category: '#a16207',
  concept: '#475569',
  data: '#0f766e',
  method: '#4338ca',
  creature: '#be123c'
};

export const TYPE_LABELS: Record<string, string> = {
  game: '游戏作品',
  character: '角色/Boss',
  skill: '技能/卡牌',
  item: '道具/装备',
  mechanic: '机制/系统',
  quest: '任务/区域',
  patch: '补丁/版本',
  entity: '通用实体',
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

export function normalizeType(entityType: string): string {
  const key = (entityType || '').toLowerCase().trim();
  return key || 'entity';
}

function colorForType(entityType: string): string {
  return TYPE_COLORS[normalizeType(entityType)] ?? '#334155';
}

function displayType(entityType: string): string {
  const key = normalizeType(entityType);
  return TYPE_LABELS[key] ? `${TYPE_LABELS[key]} (${key})` : key;
}

export function isHistoricalEdge(edge: Pick<KnowledgeGraphEdge, 'invalidAt'>): boolean {
  return Boolean(edge.invalidAt && edge.invalidAt.trim());
}

export function formatEdgeTimestamp(raw?: string): string {
  if (!raw || !raw.trim()) return '';
  const date = new Date(raw);
  if (Number.isNaN(date.getTime())) return raw.trim();
  try {
    return new Intl.DateTimeFormat('zh-CN', {
      timeZone: 'Asia/Shanghai',
      year: 'numeric',
      month: '2-digit',
      day: '2-digit',
      hour: '2-digit',
      minute: '2-digit',
      hour12: false
    }).format(date);
  } catch {
    return raw.trim();
  }
}

function pairKey(a: string, b: string): string {
  return a < b ? `${a}\u0000${b}` : `${b}\u0000${a}`;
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

export function resolveEdgeReducerAttrs(
  attrs: EdgeAttrs,
  data: {
    color?: string;
    size?: number;
    opacity?: number;
    zIndex?: number;
    labelVisibility?: 'auto' | 'visible' | 'hidden';
    visibility?: 'hidden' | 'visible';
  },
  opts: {
    hidden: boolean;
    isSelected: boolean;
    hasFocus: boolean;
    incidentToFocus: boolean;
  }
) {
  if (opts.hidden) {
    return { visibility: 'hidden' as const };
  }
  if (opts.isSelected) {
    return {
      ...data,
      color: attrs.isHistorical ? HISTORICAL_EDGE_SELECTED_COLOR : '#1d4ed8',
      size: 3,
      opacity: 1,
      zIndex: 15,
      labelVisibility: 'visible' as const
    };
  }
  if (!opts.hasFocus) {
    return data;
  }
  if (opts.incidentToFocus) {
    return {
      ...data,
      color: attrs.isHistorical ? HISTORICAL_EDGE_COLOR : '#2563eb',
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

export function buildGraphologyGraph(
  nodes: KnowledgeGraphNode[],
  edges: KnowledgeGraphEdge[],
  centerLabel: string
): Graph<NodeAttrs, EdgeAttrs> {
  const graph = new Graph<NodeAttrs, EdgeAttrs>({ multi: false, type: 'undirected' });
  const degreeMap = new Map<string, number>();
  const historicalPairCounts = new Map<string, number>();

  for (const edge of edges) {
    if (edge.source === edge.target) continue;
    degreeMap.set(edge.source, (degreeMap.get(edge.source) ?? 0) + 1);
    degreeMap.set(edge.target, (degreeMap.get(edge.target) ?? 0) + 1);
    if (isHistoricalEdge(edge)) {
      const pk = pairKey(edge.source, edge.target);
      historicalPairCounts.set(pk, (historicalPairCounts.get(pk) ?? 0) + 1);
    }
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

  // Prioritize active edges (!invalidAt) ahead of historical edges so multi:false
  // never drops a current valid fact when a superseded fact shares the same node pair.
  const orderedEdges = edges
    .map((edge, idx) => ({ edge, idx, historical: isHistoricalEdge(edge) }))
    .sort((a, b) => Number(a.historical) - Number(b.historical) || a.idx - b.idx);

  orderedEdges.forEach(({ edge, idx, historical }) => {
    if (edge.source === edge.target) return;
    if (!graph.hasNode(edge.source) || !graph.hasNode(edge.target)) return;
    if (graph.hasEdge(edge.source, edge.target)) return;
    const weight = edge.weight > 0 ? edge.weight : 1;
    const pk = pairKey(edge.source, edge.target);
    graph.addEdgeWithKey(edge.id || `edge-${idx}`, edge.source, edge.target, {
      size: Math.max(0.9, Math.min(2.6, 0.8 + Math.log1p(weight) * 0.45)),
      color: historical ? HISTORICAL_EDGE_COLOR : '#cbd5e1',
      label: edge.keywords || '',
      description: edge.description || '',
      keywords: edge.keywords || '',
      weight,
      rawId: edge.id || `edge-${idx}`,
      isHistorical: historical,
      validAt: edge.validAt?.trim() ?? '',
      invalidAt: edge.invalidAt?.trim() ?? '',
      historicalParallelCount: historicalPairCounts.get(pk) ?? 0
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
  gameCode,
  onChange,
  onPick
}: {
  value: string;
  gameCode: string;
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
        const { items } = await fetchKnowledgeGraphLabels(query, 24, controller.signal, gameCode);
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
  }, [query, gameCode, isOpen, composing]);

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
        placeholder="搜索实体（如 黑神话：悟空、催化剂）..."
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
  initialGameCode,
  initialGameName,
  onInitialLabelConsumed,
  onAskAssistant
}: KnowledgeGraphPageProps) {
  const [activeLabel, setActiveLabel] = useState(initialLabel?.trim() || '*');
  const [searchInput, setSearchInput] = useState(activeLabel === '*' ? '' : activeLabel);
  const [gameCode, setGameCode] = useState(initialGameCode?.trim() || '');
  const [includeHistorical, setIncludeHistorical] = useState(false);
  const [games, setGames] = useState<Game[]>([]);
  const [gamesLoadFailed, setGamesLoadFailed] = useState(false);
  const [gamesReloadToken, setGamesReloadToken] = useState(0);
  const [graphReloadToken, setGraphReloadToken] = useState(0);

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
  const loadSeqRef = useRef(0);

  const hoveredNodeRef = useRef<string | null>(null);
  const selectedNodeIdRef = useRef<string | null>(null);
  const selectedEdgeIdRef = useRef<string | null>(null);
  const hiddenTypesRef = useRef<Set<string>>(hiddenTypes);

  selectedNodeIdRef.current = selectedNodeId;
  selectedEdgeIdRef.current = selectedEdgeId;
  hiddenTypesRef.current = hiddenTypes;

  useEffect(() => {
    const controller = new AbortController();
    setGamesLoadFailed(false);
    void listAllGames(controller.signal)
      .then((items) => {
        if (!controller.signal.aborted) {
          setGames(items ?? []);
        }
      })
      .catch((err) => {
        if (controller.signal.aborted || (err as Error)?.name === 'AbortError') return;
        setGamesLoadFailed(true);
      });
    return () => controller.abort();
  }, [gamesReloadToken]);

  const activeGameName = useMemo(() => {
    if (!gameCode) return '';
    const found = games.find((g) => g.slug === gameCode);
    if (found?.name) return found.name;
    if (initialGameCode?.trim() === gameCode && initialGameName?.trim()) {
      return initialGameName.trim();
    }
    return gameCode;
  }, [gameCode, games, initialGameCode, initialGameName]);

  const hasGameCodeInOptions = useMemo(
    () => !gameCode || games.some((g) => g.slug === gameCode),
    [gameCode, games]
  );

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

  const loadGraph = useCallback(
    async (
      label: string,
      depth: number,
      limit: number,
      targetGameCode: string,
      historical: boolean,
      signal?: AbortSignal
    ) => {
      const seq = ++loadSeqRef.current;
      setLoading(true);
      setError(null);
      setLayoutRunning(false);
      try {
        const hasGraphOpts = Boolean(targetGameCode.trim() || historical);
        const snapshot = hasGraphOpts
          ? await fetchKnowledgeGraph(label, depth, limit, signal, {
              gameCode: targetGameCode,
              includeHistorical: historical
            })
          : await fetchKnowledgeGraph(label, depth, limit, signal);
        if (signal?.aborted || seq !== loadSeqRef.current) return;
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
        if (signal?.aborted || (err as Error)?.name === 'AbortError' || seq !== loadSeqRef.current) return;
        setNodes([]);
        setEdges([]);
        setSelectedNodeId(null);
        setSelectedEdgeId(null);
        setError((err as Error).message || '知识图谱加载失败');
      } finally {
        if (!signal?.aborted && seq === loadSeqRef.current) {
          setLoading(false);
        }
      }
    },
    []
  );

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
    void loadGraph(activeLabel, maxDepth, maxNodes, gameCode, includeHistorical, controller.signal);
    return () => controller.abort();
  }, [activeLabel, maxDepth, maxNodes, gameCode, includeHistorical, graphReloadToken, loadGraph]);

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
          edgeReducer: (edgeKey, data, attrs) => {
            const [source, target] = graph.extremities(edgeKey);
            const sourceType = graph.getNodeAttribute(source, 'entityType');
            const targetType = graph.getNodeAttribute(target, 'entityType');
            const focusId = hoveredNodeRef.current ?? selectedNodeIdRef.current;
            const hasFocus = Boolean(focusId && graph.hasNode(focusId));
            return resolveEdgeReducerAttrs(attrs, data, {
              hidden: hiddenTypesRef.current.has(sourceType) || hiddenTypesRef.current.has(targetType),
              isSelected: selectedEdgeIdRef.current === edgeKey,
              hasFocus,
              incidentToFocus: Boolean(focusId && (source === focusId || target === focusId))
            });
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

  const parallelEdgesForSelected = useMemo(() => {
    if (!selectedEdge) return [];
    const targetPair = pairKey(selectedEdge.source, selectedEdge.target);
    return edges.filter((e) => pairKey(e.source, e.target) === targetPair);
  }, [selectedEdge, edges]);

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

  function handleGameCodeChange(nextGameCode: string) {
    setGameCode(nextGameCode);
    setSearchInput('');
    setActiveLabel('*');
    setSelectedNodeId(null);
    setSelectedEdgeId(null);
    setHiddenTypes(new Set());
    setMaxNodes((prev) => (prev < DEFAULT_GLOBAL_NODES ? DEFAULT_GLOBAL_NODES : prev));
  }

  function handleSearchSubmit(event: FormEvent) {
    event.preventDefault();
    const next = searchInput.trim() || '*';
    if (next === '*') return handlePickLabel('*');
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

  function handleResetGlobalView() {
    const alreadyGlobal = gameCode === '' && activeLabel === '*';
    setGameCode('');
    setSearchInput('');
    setActiveLabel('*');
    setSelectedNodeId(null);
    setSelectedEdgeId(null);
    setHiddenTypes(new Set());
    setMaxNodes((prev) => (prev < DEFAULT_GLOBAL_NODES ? DEFAULT_GLOBAL_NODES : prev));
    if (alreadyGlobal) {
      handleFitView();
    }
  }

  const emptyMessage = useMemo(() => {
    if (gameCode && activeLabel === '*') {
      return `游戏「${activeGameName}」暂无已索引的知识图谱，请切换其他游戏或点击「全局视图」。`;
    }
    if (gameCode && activeLabel !== '*') {
      return `游戏「${activeGameName}」中未找到实体「${activeLabel}」的关联图谱，请清除搜索或点击「全局视图」。`;
    }
    if (activeLabel === '*') {
      return '当前暂无已索引的知识图谱数据，请先在知识库管理中导入文档。';
    }
    return `未找到实体「${activeLabel}」的关联图谱，请切换其他游戏或点击「全局视图」。`;
  }, [gameCode, activeGameName, activeLabel]);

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
          正在加载知识图谱并执行 ForceAtlas2 布局...
        </div>
      )}

      {!loading && error && (
        <div className="xlh-kg-overlay-status error" role="alert">
          <span>{error}</span>
          <button
            type="button"
            className="xlh-kg-retry-btn"
            onClick={() => setGraphReloadToken((n) => n + 1)}
          >
            重试
          </button>
        </div>
      )}

      {!loading && !error && nodes.length === 0 && (
        <div className="xlh-kg-overlay-status">{emptyMessage}</div>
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
          <label className="xlh-kg-select xlh-kg-select--game">
            <span>游戏</span>
            <select
              aria-label="游戏分图"
              value={gameCode}
              onChange={(event) => handleGameCodeChange(event.target.value)}
            >
              <option value="">全部游戏</option>
              {!hasGameCodeInOptions && gameCode && (
                <option value={gameCode}>{activeGameName}</option>
              )}
              {games.map((item) => (
                <option key={item.slug} value={item.slug}>
                  {item.name}
                </option>
              ))}
            </select>
          </label>

          <GraphSearchInput
            value={searchInput}
            gameCode={gameCode}
            onChange={setSearchInput}
            onPick={handlePickLabel}
          />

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

          <label className="xlh-kg-toggle">
            <input
              type="checkbox"
              aria-label="包含历史关系"
              checked={includeHistorical}
              onChange={(event) => setIncludeHistorical(event.target.checked)}
            />
            <span>历史关系</span>
          </label>

          <button type="submit" className="xlh-kg-submit-btn">
            定位
          </button>
          <button type="button" className="xlh-kg-global-btn" onClick={handleResetGlobalView}>
            全局视图
          </button>

          {gamesLoadFailed && (
            <button
              type="button"
              className="xlh-kg-games-error-btn"
              onClick={() => setGamesReloadToken((n) => n + 1)}
            >
              游戏列表加载失败，点击重试
            </button>
          )}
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

      {/* Bottom-Left Vertical Control Dock + Collapsible Legend Popover */}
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
            {includeHistorical && (
              <div className="xlh-kg-legend-edge-note">
                <span>
                  <i style={{ backgroundColor: '#2563eb' }} /> 当前有效边
                </span>
                <span>
                  <i style={{ backgroundColor: HISTORICAL_EDGE_COLOR }} /> 历史失效边
                </span>
              </div>
            )}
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
                    {selectedNeighbors.slice(0, 24).map(({ edge, peer }) => {
                      const historical = isHistoricalEdge(edge);
                      return (
                        <li key={`${edge.id}-${peer.id}`}>
                          <button
                            type="button"
                            className={`xlh-kg-neighbor-btn${historical ? ' is-historical' : ''}`}
                            onClick={() => focusNodeInCamera(peer.id)}
                          >
                            <span className="xlh-kg-neighbor-title">
                              <i style={{ backgroundColor: colorForType(peer.entityType) }} />
                              {peer.label}
                              {historical && (
                                <span className="xlh-kg-historical-badge">历史关系（已失效）</span>
                              )}
                            </span>
                            {(edge.description || edge.keywords) && (
                              <span className="xlh-kg-neighbor-rel">
                                {edge.description || edge.keywords}
                              </span>
                            )}
                            {historical && (edge.validAt || edge.invalidAt) && (
                              <span className="xlh-kg-edge-time">
                                {edge.validAt ? `生效：${formatEdgeTimestamp(edge.validAt)}` : ''}
                                {edge.validAt && edge.invalidAt ? ' · ' : ''}
                                {edge.invalidAt ? `失效：${formatEdgeTimestamp(edge.invalidAt)}` : ''}
                              </span>
                            )}
                          </button>
                        </li>
                      );
                    })}
                  </ul>
                </div>
              )}
            </>
          )}

          {!selectedNode && selectedEdge && (
            <>
              <div className="xlh-kg-inspector-head">
                <span
                  className="xlh-kg-type-badge"
                  style={{
                    backgroundColor: isHistoricalEdge(selectedEdge)
                      ? HISTORICAL_EDGE_SELECTED_COLOR
                      : '#1d4ed8'
                  }}
                >
                  {isHistoricalEdge(selectedEdge) ? '历史关系（已失效）' : '实体关系'}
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
              {isHistoricalEdge(selectedEdge) && (selectedEdge.validAt || selectedEdge.invalidAt) && (
                <p className="xlh-kg-edge-time">
                  {selectedEdge.validAt ? `生效：${formatEdgeTimestamp(selectedEdge.validAt)}` : ''}
                  {selectedEdge.validAt && selectedEdge.invalidAt ? ' · ' : ''}
                  {selectedEdge.invalidAt ? `失效：${formatEdgeTimestamp(selectedEdge.invalidAt)}` : ''}
                </p>
              )}
              {parallelEdgesForSelected.length > 1 && (
                <div className="xlh-kg-neighbors">
                  <h3>同节点对全部关系（{parallelEdgesForSelected.length}）</h3>
                  <ul>
                    {parallelEdgesForSelected.map((pe) => {
                      const hist = isHistoricalEdge(pe);
                      return (
                        <li key={pe.id} className={`xlh-kg-parallel-edge${hist ? ' is-historical' : ''}`}>
                          <div>
                            <strong>{pe.keywords || 'RELATES_TO'}</strong>
                            {hist && <span className="xlh-kg-historical-badge">历史关系（已失效）</span>}
                          </div>
                          <span className="xlh-kg-neighbor-rel">{pe.description || '暂无关系描述。'}</span>
                          {hist && (pe.validAt || pe.invalidAt) && (
                            <span className="xlh-kg-edge-time">
                              {pe.validAt ? `生效：${formatEdgeTimestamp(pe.validAt)}` : ''}
                              {pe.validAt && pe.invalidAt ? ' · ' : ''}
                              {pe.invalidAt ? `失效：${formatEdgeTimestamp(pe.invalidAt)}` : ''}
                            </span>
                          )}
                        </li>
                      );
                    })}
                  </ul>
                </div>
              )}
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

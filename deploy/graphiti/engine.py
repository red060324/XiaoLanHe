"""Core Graphiti + FalkorDB service orchestration decoupled from FastAPI transport."""

import asyncio
from datetime import datetime, timezone
from typing import Any, Dict, List, Optional, Sequence, Tuple

from adapters import (
    AliyunReranker,
    fuse_rrf_candidates,
    is_historical_query,
    normalize_group_id,
    parse_redis_info_rss_bytes,
)
from schema import CUSTOM_EXTRACTION_INSTRUCTIONS


def _iso_or_empty(val: Any) -> str:
    if val is None:
        return ""
    if isinstance(val, datetime):
        return val.isoformat()
    return str(val)


def _edge_episode_uuids(edge: Any) -> List[str]:
    eps = getattr(edge, "episodes", None)
    if isinstance(eps, (list, tuple)):
        return [str(x).strip() for x in eps if str(x).strip()]
    if isinstance(edge, dict):
        raw = edge.get("episodes") or []
        return [str(x).strip() for x in raw if str(x).strip()]
    return []


def _get_attr(obj: Any, name: str, default: Any = None) -> Any:
    if isinstance(obj, dict):
        return obj.get(name, default)
    return getattr(obj, name, default)


class GraphitiService:
    """Implements health, ingestion, deletion, dual-channel search, and Cypher graph queries."""

    def __init__(
        self,
        *,
        graphiti_client: Any,
        falkor_client: Any,
        reranker: Optional[AliyunReranker] = None,
        entity_types: Optional[Dict[str, Any]] = None,
        bulk_batch_limit: int = 3,
        max_coroutines: int = 4,
    ):
        self.graphiti = graphiti_client
        self.falkor = falkor_client
        self.reranker = reranker
        self.entity_types = entity_types
        self.bulk_batch_limit = max(1, min(bulk_batch_limit, 3))
        self.max_coroutines = max(1, min(max_coroutines, 4))

    async def health(self) -> Dict[str, Any]:
        pong = await self.falkor.ping()
        if not pong:
            raise RuntimeError("falkordb ping failed")
        info_raw = await self.falkor.info_memory()
        if isinstance(info_raw, dict):
            rss_bytes = int(info_raw.get("used_memory_rss", 0))
        else:
            rss_bytes = parse_redis_info_rss_bytes(str(info_raw))
        graphs = await self.falkor.list_graphs()
        game_graphs = [g for g in graphs if g != "default_db"]
        return {
            "status": "ok",
            "engine": "graphiti",
            "graphiti_version": "1.0.1",
            "falkordb_rss_bytes": rss_bytes,
            "graphs": game_graphs,
        }

    async def ingest_episodes(
        self,
        *,
        game_code: str,
        source_type: str,
        mode: str,
        episodes: Sequence[Dict[str, Any]],
    ) -> Dict[str, Any]:
        group_id = normalize_group_id(game_code)
        is_patch = (source_type or "").strip().lower() == "patch_note" or (mode or "").strip().lower() == "temporal"

        results: List[Dict[str, Any]] = []
        if is_patch:
            # Strict sequential single add_episode for bi-temporal edge invalidation.
            for ep in episodes:
                results.append(await self._ingest_one(ep, group_id=group_id))
            return {"group_id": group_id, "mode": "temporal", "results": results}

        # Static wiki_guide: bounded batches (<= 3) returning per-episode status for PG resume.
        sem = asyncio.Semaphore(self.max_coroutines)

        async def _bounded(ep_item: Dict[str, Any]) -> Dict[str, Any]:
            async with sem:
                return await self._ingest_one(ep_item, group_id=group_id)

        ep_list = list(episodes)
        for i in range(0, len(ep_list), self.bulk_batch_limit):
            batch = ep_list[i : i + self.bulk_batch_limit]
            batch_res = await asyncio.gather(*(_bounded(ep) for ep in batch))
            results.extend(batch_res)
        return {"group_id": group_id, "mode": "bulk", "results": results}

    async def _ingest_one(self, ep: Dict[str, Any], *, group_id: str) -> Dict[str, Any]:
        seq_index = int(ep.get("seq_index", 0))
        ref_raw = ep.get("reference_time")
        if isinstance(ref_raw, datetime):
            ref_time = ref_raw
        elif isinstance(ref_raw, str) and ref_raw.strip():
            ref_time = datetime.fromisoformat(ref_raw.strip().replace("Z", "+00:00"))
        else:
            ref_time = datetime.now(timezone.utc)

        kwargs: Dict[str, Any] = {
            "name": str(ep.get("name") or f"episode-{seq_index}"),
            "episode_body": str(ep.get("content") or ""),
            "source_description": str(ep.get("source_description") or ""),
            "reference_time": ref_time,
            "group_id": group_id,
            "custom_extraction_instructions": CUSTOM_EXTRACTION_INSTRUCTIONS,
        }
        if self.entity_types:
            kwargs["entity_types"] = self.entity_types
        if ep.get("source") is not None:
            kwargs["source"] = ep["source"]

        try:
            res = await self.graphiti.add_episode(**kwargs)
            ep_obj = _get_attr(res, "episode")
            ep_uuid = str(_get_attr(ep_obj, "uuid", "") or "")
            return {
                "seq_index": seq_index,
                "episode_uuid": ep_uuid,
                "status": "PROCESSED",
                "error": "",
            }
        except Exception as exc:
            return {
                "seq_index": seq_index,
                "episode_uuid": "",
                "status": "FAILED",
                "error": f"{type(exc).__name__}: {str(exc)[:300]}",
            }

    async def delete_episode(self, *, episode_uuid: str, game_code: str) -> Dict[str, Any]:
        group_id = normalize_group_id(game_code)
        await self.graphiti.remove_episode(episode_uuid, group_id=group_id)
        return {"episode_uuid": episode_uuid, "group_id": group_id, "status": "deleted"}

    async def search(
        self,
        *,
        query: str,
        group_ids: Sequence[str],
        limit: int = 10,
        include_historical: bool = False,
        pg_candidates: Sequence[Dict[str, Any]] = (),
    ) -> Dict[str, Any]:
        effective_historical = bool(include_historical) or is_historical_query(query)
        normalized_groups = []
        seen_g = set()
        for g in group_ids:
            ng = normalize_group_id(g)
            if ng not in seen_g:
                seen_g.add(ng)
                normalized_groups.append(ng)
        if not normalized_groups:
            normalized_groups = ["global"]

        search_limit = max(limit * 2, 10)
        res = await self.graphiti.search(
            query,
            group_ids=normalized_groups,
            scope=["edges", "nodes"],
            search_methods=["cosine_similarity", "bm25"],
            reranker="rrf",
            limit=search_limit,
        )
        raw_edges = list(_get_attr(res, "edges", []) or [])
        raw_nodes = list(_get_attr(res, "nodes", []) or [])

        active_edges: List[Any] = []
        invalidated_edges: List[Any] = []
        active_node_uuids = set()
        for edge in raw_edges:
            inv = _get_attr(edge, "invalid_at")
            if inv is None or str(inv).strip() == "":
                active_edges.append(edge)
                src_u = str(_get_attr(edge, "source_node_uuid", "") or "")
                tgt_u = str(_get_attr(edge, "target_node_uuid", "") or "")
                if src_u:
                    active_node_uuids.add(src_u)
                if tgt_u:
                    active_node_uuids.add(tgt_u)
            else:
                invalidated_edges.append(edge)

        # Query-scoped superseded episode UUID mapping: tracks episodes whose
        # matched edge was invalidated by an active replacement in this query.
        superseded_ep_meta: Dict[str, Tuple[str, str]] = {}
        for edge in invalidated_edges:
            src_u = str(_get_attr(edge, "source_node_uuid", "") or "")
            tgt_u = str(_get_attr(edge, "target_node_uuid", "") or "")
            has_replacement = (
                bool(active_edges)
                and (not src_u and not tgt_u or src_u in active_node_uuids or tgt_u in active_node_uuids)
            )
            if has_replacement:
                valid_s = _iso_or_empty(_get_attr(edge, "valid_at"))
                invalid_s = _iso_or_empty(_get_attr(edge, "invalid_at"))
                for ep_u in _edge_episode_uuids(edge):
                    superseded_ep_meta.setdefault(ep_u, (valid_s, invalid_s))

        candidates: List[Dict[str, Any]] = []
        selected_edges = active_edges if not effective_historical else (active_edges + invalidated_edges)
        for idx, edge in enumerate(selected_edges):
            fact = str(_get_attr(edge, "fact", "") or "").strip()
            if not fact:
                continue
            inv = _iso_or_empty(_get_attr(edge, "invalid_at"))
            valid = _iso_or_empty(_get_attr(edge, "valid_at"))
            ep_uuids = _edge_episode_uuids(edge)
            attrs: Dict[str, str] = {
                "relation": str(_get_attr(edge, "name", "") or ""),
                "group_id": str(_get_attr(edge, "group_id", "") or ""),
            }
            if valid:
                attrs["valid_at"] = valid
            if inv:
                attrs["invalid_at"] = inv
                attrs["temporal_status"] = "historical"
            candidates.append(
                {
                    "kind": "relationship",
                    "text": fact,
                    "episode_uuid": ep_uuids[0] if ep_uuids else "",
                    "source_key": "",
                    "attributes": attrs,
                    "_channel": "graph_edge",
                    "_dedupe_key": f"rel:{_get_attr(edge, 'uuid', idx)}",
                }
            )

        for idx, node in enumerate(raw_nodes):
            name = str(_get_attr(node, "name", "") or "").strip()
            summary = str(_get_attr(node, "summary", "") or "").strip()
            text = f"{name}: {summary}" if summary else name
            if not text:
                continue
            candidates.append(
                {
                    "kind": "entity",
                    "text": text,
                    "episode_uuid": str(_get_attr(node, "episode_uuid", "") or ""),
                    "source_key": "",
                    "attributes": {
                        "entity_name": name,
                        "group_id": str(_get_attr(node, "group_id", "") or ""),
                    },
                    "_channel": "graph_node",
                    "_dedupe_key": f"ent:{_get_attr(node, 'uuid', idx)}",
                }
            )

        # Merge PG exact-term chapter candidates with query-scoped bi-temporal filtering.
        for idx, pg_item in enumerate(pg_candidates):
            ep_u = str(pg_item.get("episode_uuid") or "").strip()
            content = str(pg_item.get("content") or "").strip()
            if not content:
                continue
            superseded_info = superseded_ep_meta.get(ep_u) if ep_u else None
            if superseded_info is not None and not effective_historical:
                # Filter superseded PG chapter for normal queries so outdated patch values do not leak.
                continue
            attrs = dict(pg_item.get("attributes") or {})
            if pg_item.get("patch_version"):
                attrs["patch_version"] = str(pg_item["patch_version"])
            if pg_item.get("heading_path"):
                attrs["heading_path"] = str(pg_item["heading_path"])
            if superseded_info is not None and effective_historical:
                valid_s, invalid_s = superseded_info
                attrs["temporal_status"] = "historical"
                if valid_s:
                    attrs["valid_at"] = valid_s
                if invalid_s:
                    attrs["invalid_at"] = invalid_s
            candidates.append(
                {
                    "kind": "chunk",
                    "text": content,
                    "episode_uuid": ep_u,
                    "source_key": str(pg_item.get("source_key") or ""),
                    "attributes": attrs,
                    "_channel": "pg_chunk",
                    "_dedupe_key": f"chunk:{ep_u or idx}",
                }
            )

        rerank_degraded = False
        ranked_items: List[Dict[str, Any]]
        if self.reranker is not None and candidates:
            passages = [c["text"] for c in candidates]
            try:
                scored_pairs = await self.reranker.rank(query, passages)
                # Map passages back preserving duplicates deterministically.
                by_text: Dict[str, List[Dict[str, Any]]] = {}
                for c in candidates:
                    by_text.setdefault(c["text"], []).append(c)
                ranked_items = []
                for text_val, score_val in scored_pairs:
                    bucket = by_text.get(text_val)
                    if not bucket:
                        continue
                    chosen = bucket.pop(0)
                    clean = {k: v for k, v in chosen.items() if not k.startswith("_")}
                    clean["score"] = round(float(score_val), 6)
                    ranked_items.append(clean)
            except Exception:
                rerank_degraded = True
                ranked_items = fuse_rrf_candidates(candidates)
        else:
            ranked_items = fuse_rrf_candidates(candidates)

        if limit > 0 and len(ranked_items) > limit:
            ranked_items = ranked_items[:limit]

        return {
            "items": ranked_items,
            "include_historical": effective_historical,
            "rerank_degraded": rerank_degraded,
            "group_ids": normalized_groups,
        }

    async def graph_labels(
        self,
        *,
        game_code: str = "",
        limit: int = 200,
    ) -> Dict[str, Any]:
        target_graphs = await self._resolve_graphs(game_code)
        labels: List[str] = []
        seen = set()
        for gname in target_graphs:
            rows = await self.falkor.query(
                gname,
                "MATCH (n:Entity) RETURN n.name AS name ORDER BY n.name ASC LIMIT $lim",
                {"lim": max(limit, 200)},
            )
            for row in rows:
                name = str(row[0] or "").strip() if row else ""
                if name and name not in seen:
                    seen.add(name)
                    labels.append(name)
        labels.sort()
        return {"labels": labels[:limit] if limit > 0 else labels, "total": len(labels)}

    async def graph_snapshot(
        self,
        *,
        label: str = "*",
        game_code: str = "",
        max_depth: int = 2,
        max_nodes: int = 200,
        include_historical: bool = False,
    ) -> Dict[str, Any]:
        target_graphs = await self._resolve_graphs(game_code)
        nodes_map: Dict[str, Dict[str, Any]] = {}
        edges_list: List[Dict[str, Any]] = []
        seen_edges = set()
        is_truncated = False

        inv_filter = "" if include_historical else " AND r.invalid_at IS NULL"
        per_graph_limit = max(1, max_nodes)

        for gname in target_graphs:
            if len(nodes_map) >= max_nodes:
                is_truncated = True
                break
            remaining = max_nodes - len(nodes_map)
            if not label or label == "*":
                node_rows = await self.falkor.query(
                    gname,
                    "MATCH (n:Entity) OPTIONAL MATCH (n)-[r:RELATES_TO]-() "
                    "RETURN n.uuid, n.name, labels(n), n.summary, count(r) AS deg "
                    "ORDER BY deg DESC, n.name ASC LIMIT $lim",
                    {"lim": remaining + 1},
                )
            else:
                hop = max(1, min(max_depth, 3))
                node_rows = await self.falkor.query(
                    gname,
                    f"MATCH (root:Entity {{name: $label}}) "
                    f"OPTIONAL MATCH (root)-[:RELATES_TO*1..{hop}]-(m:Entity) "
                    "WITH collect(DISTINCT root) + collect(DISTINCT m) AS ns "
                    "UNWIND ns AS n WITH DISTINCT n WHERE n IS NOT NULL "
                    "RETURN n.uuid, n.name, labels(n), n.summary, 0 AS deg LIMIT $lim",
                    {"label": label, "lim": min(remaining + 1, per_graph_limit + 1)},
                )

            if len(node_rows) > remaining:
                is_truncated = True
                node_rows = node_rows[:remaining]

            graph_node_ids: List[str] = []
            for row in node_rows:
                uid = str(row[0] or row[1])
                name = str(row[1] or uid)
                lbls = row[2] if len(row) > 2 and isinstance(row[2], list) else []
                etype = next((str(x) for x in lbls if str(x) != "Entity"), "Entity")
                summary = str(row[3] or "").strip() if len(row) > 3 else ""
                node_id = f"{gname}:{uid}"
                graph_node_ids.append(uid)
                nodes_map[node_id] = {
                    "id": node_id,
                    "label": name,
                    "entity_type": etype,
                    "descriptions": [summary] if summary else [],
                }

            if graph_node_ids:
                edge_rows = await self.falkor.query(
                    gname,
                    "MATCH (a:Entity)-[r:RELATES_TO]->(b:Entity) "
                    f"WHERE a.uuid IN $ids AND b.uuid IN $ids{inv_filter} "
                    "RETURN r.uuid, a.uuid, b.uuid, r.name, r.fact, r.valid_at, r.invalid_at LIMIT $lim",
                    {"ids": graph_node_ids, "lim": max_nodes * 4},
                )
                for erow in edge_rows:
                    euid = str(erow[0] or f"{erow[1]}-{erow[3]}-{erow[2]}")
                    full_eid = f"{gname}:{euid}"
                    if full_eid in seen_edges:
                        continue
                    seen_edges.add(full_eid)
                    edges_list.append(
                        {
                            "id": full_eid,
                            "source": f"{gname}:{erow[1]}",
                            "target": f"{gname}:{erow[2]}",
                            "keywords": str(erow[3] or ""),
                            "description": str(erow[4] or ""),
                            "weight": 1.0,
                            "valid_at": _iso_or_empty(erow[5] if len(erow) > 5 else None),
                            "invalid_at": _iso_or_empty(erow[6] if len(erow) > 6 else None),
                        }
                    )

        return {
            "label": label or "*",
            "nodes": list(nodes_map.values()),
            "edges": edges_list,
            "is_truncated": is_truncated,
        }

    async def _resolve_graphs(self, game_code: str) -> List[str]:
        all_graphs = await self.falkor.list_graphs()
        if game_code and game_code.strip():
            target = normalize_group_id(game_code)
            return [target] if target in all_graphs else []
        return sorted(g for g in all_graphs if g and g != "default_db")

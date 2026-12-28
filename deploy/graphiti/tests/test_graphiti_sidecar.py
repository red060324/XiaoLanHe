"""Zero-skip offline unit tests for Graphiti sidecar (covers V4, V5, V6, V7)."""

import asyncio
import json
from pathlib import Path
import sys
from types import SimpleNamespace
import unittest

SIDECAR_DIR = Path(__file__).resolve().parents[1]
if str(SIDECAR_DIR) not in sys.path:
    sys.path.insert(0, str(SIDECAR_DIR))

from adapters import (  # noqa: E402
    AliyunReranker,
    BatchedDashScopeEmbedder,
    call_llm_with_schema_retry,
    is_historical_query,
    normalize_group_id,
    parse_redis_info_rss_bytes,
)
from auth import validate_bearer_header  # noqa: E402
from config import SidecarConfig  # noqa: E402
from engine import GraphitiService, _select_balanced_results  # noqa: E402


class _FakeModel:
    __name__ = "EdgeDuplicate"
    model_fields = {
        "duplicate_facts": SimpleNamespace(is_required=lambda: True),
        "contradicted_facts": SimpleNamespace(is_required=lambda: True),
    }

    @classmethod
    def model_json_schema(cls):
        return {
            "type": "object",
            "title": "EdgeDuplicate",
            "properties": {
                "duplicate_facts": {"type": "array"},
                "contradicted_facts": {"type": "array"},
            },
            "required": ["duplicate_facts", "contradicted_facts"],
        }

    @classmethod
    def model_validate(cls, data):
        if "duplicate_facts" not in data or "contradicted_facts" not in data:
            raise ValueError("missing required fields")
        return data


class _FakeGraphiti:
    def __init__(self, edges=None, nodes=None):
        self.add_calls = []
        self.remove_calls = []
        self.search_calls = []
        self._edges = edges or []
        self._nodes = nodes or []

    async def add_episode(self, **kwargs):
        self.add_calls.append(kwargs)
        idx = len(self.add_calls)
        return SimpleNamespace(episode=SimpleNamespace(uuid=f"ep-uuid-{idx}"))

    async def remove_episode(self, episode_uuid, *, group_id):
        self.remove_calls.append((episode_uuid, group_id))

    async def search(self, query, **kwargs):
        self.search_calls.append((query, kwargs))
        return SimpleNamespace(edges=list(self._edges), nodes=list(self._nodes))


class _FakeFalkor:
    def __init__(self, alive=True, graphs=None, query_fn=None):
        self.alive = alive
        self.graphs = graphs if graphs is not None else ["default_db", "slay_the_spire", "apex_legends"]
        self.query_fn = query_fn
        self.queries = []

    async def ping(self):
        if not self.alive:
            raise ConnectionError("falkordb down")
        return True

    async def info_memory(self):
        return "# Memory\nused_memory:1048576\nused_memory_rss:19349504\n"

    async def list_graphs(self):
        return list(self.graphs)

    async def query(self, graph_name, cypher, params=None):
        self.queries.append((graph_name, cypher, params or {}))
        if self.query_fn is not None:
            return self.query_fn(graph_name, cypher, params or {})
        return []


class TestGraphitiSidecar(unittest.TestCase):
    # V4: group_id normalization, patch vs bulk mode, and dual-channel bi-temporal filtering
    def test_v4_group_id_and_bitemporal_dual_channel_filtering(self):
        self.assertEqual(normalize_group_id("slay-the-spire"), "slay_the_spire")
        self.assertEqual(normalize_group_id(""), "global")
        self.assertTrue(is_historical_query("有毒烟雾改版之前是多少层中毒"))
        self.assertTrue(is_historical_query("What was Catalyst before nerf?"))
        self.assertFalse(is_historical_query("杀戮尖塔有毒烟雾几层中毒"))

        old_edge = SimpleNamespace(
            uuid="e-old",
            name="HAS_CARD_EFFECT",
            fact="有毒烟雾每回合开始对所有敌人施加2层中毒。",
            source_node_uuid="n-silent",
            target_node_uuid="n-fumes",
            group_id="slay_the_spire",
            valid_at="2026-12-25T08:00:00+00:00",
            invalid_at="2026-12-26T00:00:00+00:00",
            episodes=["ep-old-1"],
        )
        new_edge = SimpleNamespace(
            uuid="e-new",
            name="BUFFED",
            fact="有毒烟雾调整为每回合开始对所有敌人施加3层中毒。",
            source_node_uuid="n-patch",
            target_node_uuid="n-fumes",
            group_id="slay_the_spire",
            valid_at="2026-12-26T00:00:00+00:00",
            invalid_at=None,
            episodes=["ep-patch-2"],
        )
        fake_g = _FakeGraphiti(edges=[old_edge, new_edge], nodes=[])
        svc = GraphitiService(graphiti_client=fake_g, falkor_client=_FakeFalkor(), reranker=None)

        pg_candidates = [
            {
                "episode_uuid": "ep-old-1",
                "source_key": "xlh-g-slay-the-spire-old.txt",
                "content": "旧攻略原文：有毒烟雾每回合施加2层中毒。",
            },
            {
                "episode_uuid": "ep-patch-2",
                "source_key": "xlh-g-slay-the-spire-patch.txt",
                "content": "2.4补丁原文：有毒烟雾改为每回合施加3层中毒。",
            },
        ]

        # Active query must filter BOTH old_edge AND superseded PG chunk ep-old-1!
        active_res = asyncio.run(
            svc.search(
                query="有毒烟雾每回合施加几层中毒",
                group_ids=["slay-the-spire"],
                limit=10,
                include_historical=False,
                pg_candidates=pg_candidates,
            )
        )
        self.assertFalse(active_res["include_historical"])
        self.assertEqual(active_res["group_ids"], ["slay_the_spire"])
        texts = [item["text"] for item in active_res["items"]]
        self.assertTrue(any("3层中毒" in t for t in texts))
        self.assertFalse(any("2层中毒" in t for t in texts), f"outdated 2-poison leaked: {texts}")

        # Historical query must return BOTH old_edge and ep-old-1 with temporal_status=historical!
        hist_res = asyncio.run(
            svc.search(
                query="有毒烟雾改版前几层中毒",
                group_ids=["slay-the-spire"],
                limit=10,
                include_historical=False,
                pg_candidates=pg_candidates,
            )
        )
        self.assertTrue(hist_res["include_historical"])
        old_items = [it for it in hist_res["items"] if "2层中毒" in it["text"]]
        self.assertEqual(len(old_items), 2, f"expected both old edge and old PG chunk, got {hist_res['items']}")
        for it in old_items:
            self.assertEqual(it["attributes"].get("temporal_status"), "historical")
            self.assertEqual(it["attributes"].get("invalid_at"), "2026-12-26T00:00:00+00:00")

        # Patch ingestion runs sequentially as temporal mode; static wiki runs bulk mode with batch<=3
        patch_out = asyncio.run(
            svc.ingest_episodes(
                game_code="slay-the-spire",
                source_type="patch_note",
                mode="bulk",
                episodes=[{"seq_index": 0, "name": "p1", "content": "patch body"}],
            )
        )
        self.assertEqual(patch_out["mode"], "temporal")
        self.assertEqual(patch_out["results"][0]["status"], "PROCESSED")

    # V5: Auth middleware, fail-fast empty key, LLM enable_thinking=False + json_schema retry & exhaustion, Embedder batch<=10
    def test_v5_auth_llm_retry_and_embedder_batching(self):
        secret = "k" * 40
        self.assertFalse(validate_bearer_header(None, secret))
        self.assertFalse(validate_bearer_header("Bearer wrong", secret))
        self.assertFalse(validate_bearer_header("Basic " + secret, secret))
        self.assertTrue(validate_bearer_header("Bearer " + secret, secret))

        with self.assertRaises(ValueError):
            SidecarConfig.from_env({"XLH_GRAPHITI_API_KEY": ""})
        with self.assertRaises(ValueError):
            SidecarConfig.from_env({"XLH_GRAPHITI_API_KEY": "too-short"})
        # Legacy XLH_LIGHTRAG_LLM_* vars must NOT satisfy Graphiti LLM requirements
        with self.assertRaises(ValueError):
            SidecarConfig.from_env(
                {
                    "XLH_GRAPHITI_API_KEY": secret,
                    "XLH_LIGHTRAG_LLM_BASE_URL": "https://legacy.example/v1",
                    "XLH_LIGHTRAG_LLM_API_KEY": "legacy-key",
                    "XLH_LIGHTRAG_EMBEDDING_MODEL": "legacy-embed",
                }
            )
        # Missing GRAPHITI_LLM_BASE_URL or GRAPHITI_LLM_API_KEY must fail fast independently
        with self.assertRaises(ValueError):
            SidecarConfig.from_env(
                {
                    "XLH_GRAPHITI_API_KEY": secret,
                    "GRAPHITI_LLM_BASE_URL": "",
                    "GRAPHITI_LLM_API_KEY": "dashscope-key",
                }
            )
        with self.assertRaises(ValueError):
            SidecarConfig.from_env(
                {
                    "XLH_GRAPHITI_API_KEY": secret,
                    "GRAPHITI_LLM_BASE_URL": "https://dashscope.aliyuncs.com/compatible-mode/v1",
                    "GRAPHITI_LLM_API_KEY": "",
                }
            )
        cfg = SidecarConfig.from_env(
            {
                "XLH_GRAPHITI_API_KEY": secret,
                "GRAPHITI_LLM_BASE_URL": "https://dashscope.aliyuncs.com/compatible-mode/v1",
                "GRAPHITI_LLM_API_KEY": "dashscope-key",
                "XLH_LIGHTRAG_EMBEDDING_MODEL": "legacy-should-be-ignored",
            }
        )
        self.assertEqual(cfg.api_key, secret)
        self.assertEqual(cfg.llm_base_url, "https://dashscope.aliyuncs.com/compatible-mode/v1")
        self.assertEqual(cfg.llm_api_key, "dashscope-key")
        self.assertEqual(cfg.embedding_model, "qwen3.7-text-embedding-flash")

        # Sub-case 1: 1st attempt echoes JSON Schema, 2nd succeeds -> recovers cleanly
        seen_kwargs = []
        schema_echo = json.dumps(_FakeModel.model_json_schema())
        valid_payload = json.dumps({"duplicate_facts": [], "contradicted_facts": [0]})
        responses_recover = [schema_echo, valid_payload]

        async def _invoke_recover(req_kwargs):
            seen_kwargs.append(req_kwargs)
            return responses_recover.pop(0)

        out = asyncio.run(
            call_llm_with_schema_retry(
                _invoke_recover,
                model="qwen3.8-flash",
                messages=[{"role": "user", "content": "test"}],
                response_model=_FakeModel,
                max_retries=2,
            )
        )
        self.assertEqual(out, {"duplicate_facts": [], "contradicted_facts": [0]})
        self.assertEqual(len(seen_kwargs), 2)
        self.assertEqual(seen_kwargs[0]["extra_body"], {"enable_thinking": False})
        self.assertEqual(seen_kwargs[0]["response_format"]["type"], "json_schema")

        # Sub-case 2: 3 consecutive Schema-echo attempts (> max 2 retries) -> explicit RuntimeError
        exhaust_calls = []

        async def _invoke_exhaust(req_kwargs):
            exhaust_calls.append(req_kwargs)
            return schema_echo

        with self.assertRaises(RuntimeError):
            asyncio.run(
                call_llm_with_schema_retry(
                    _invoke_exhaust,
                    model="qwen3.8-flash",
                    messages=[{"role": "user", "content": "test"}],
                    response_model=_FakeModel,
                    max_retries=2,
                )
            )
        self.assertEqual(len(exhaust_calls), 3)

        # Embedder batching: 25 items -> 10 + 10 + 5 batches with explicit dimensions=1024
        embed_batches = []

        async def _fake_embed(*, input, model, dimensions):
            embed_batches.append((len(input), model, dimensions))
            return SimpleNamespace(data=[SimpleNamespace(embedding=[0.1] * 1024) for _ in input])

        embedder = BatchedDashScopeEmbedder(_fake_embed, model="qwen3.7-text-embedding-flash", embedding_dim=1024)
        vecs = asyncio.run(embedder.create_batch([f"text-{i}" for i in range(25)]))
        self.assertEqual(len(vecs), 25)
        self.assertEqual([b[0] for b in embed_batches], [10, 10, 5])
        self.assertTrue(all(b[2] == 1024 for b in embed_batches))

    # V6: qwen3-rerank 500/timeout fail-open to RRF vs FalkorDB down fail-closed health
    def test_v6_rerank_fail_open_and_health_fail_closed(self):
        async def _broken_post(*args, **kwargs):
            raise RuntimeError("dashscope 500")

        reranker = AliyunReranker(api_key="k" * 40, post_fn=_broken_post)
        edge = SimpleNamespace(
            uuid="e-1",
            name="SYNERGIZES_WITH",
            fact="周密计划保留催化剂组合。",
            source_node_uuid="n-1",
            target_node_uuid="n-2",
            group_id="slay_the_spire",
            valid_at="2026-12-25T08:00:00+00:00",
            invalid_at=None,
            episodes=["ep-1"],
        )
        svc = GraphitiService(
            graphiti_client=_FakeGraphiti(edges=[edge]),
            falkor_client=_FakeFalkor(alive=True),
            reranker=reranker,
        )
        res = asyncio.run(
            svc.search(
                query="催化剂",
                group_ids=["slay_the_spire"],
                limit=5,
                pg_candidates=[{"episode_uuid": "ep-1", "source_key": "xlh-g-slay-the-spire-1.txt", "content": "催化剂使中毒翻倍"}],
            )
        )
        self.assertTrue(res["rerank_degraded"])
        self.assertEqual(len(res["items"]), 2)

        # Health OK reports RSS bytes (not used_memory)
        health_ok = asyncio.run(svc.health())
        self.assertEqual(health_ok["falkordb_rss_bytes"], 19349504)
        self.assertEqual(parse_redis_info_rss_bytes("used_memory:100\nused_memory_rss:2048\n"), 2048)

        # FalkorDB down -> health raises (mapped to HTTP 503 fail-closed)
        svc_down = GraphitiService(graphiti_client=_FakeGraphiti(), falkor_client=_FakeFalkor(alive=False))
        with self.assertRaises(ConnectionError):
            asyncio.run(svc_down.health())

    # V7: graph labels & snapshot with/without game_code and include_historical
    def test_v7_graph_labels_and_snapshot_scoping(self):
        def _fake_query(graph_name, cypher, params):
            if "RETURN n.name AS name" in cypher:
                if graph_name == "slay_the_spire":
                    return [["催化剂(Catalyst)"], ["静默猎手"]]
                return [["催化剂(Catalyst)"], ["恶灵(Wraith)"]]
            if "MATCH (n:Entity)" in cypher:
                if graph_name == "slay_the_spire":
                    return [["u1", "催化剂(Catalyst)", ["Entity", "Skill"], "中毒翻倍", 3]]
                return [["u2", "恶灵(Wraith)", ["Entity", "Character"], "游击位", 2]]
            if "MATCH (a:Entity)-[r:RELATES_TO]->(b:Entity)" in cypher:
                if "r.invalid_at IS NULL" in cypher:
                    return [["e1", "u1", "u1", "ACTIVE", "现行有效", "2026-12-26", None]]
                return [
                    ["e1", "u1", "u1", "ACTIVE", "现行有效", "2026-12-26", None],
                    ["e0", "u1", "u1", "OLD", "历史失效", "2026-12-25", "2026-12-26"],
                ]
            return []

        falkor = _FakeFalkor(graphs=["default_db", "slay_the_spire", "apex_legends"], query_fn=_fake_query)
        svc = GraphitiService(graphiti_client=_FakeGraphiti(), falkor_client=falkor)

        # Scoped labels -> only slay_the_spire
        lbl_scoped = asyncio.run(svc.graph_labels(game_code="slay-the-spire", limit=10))
        self.assertEqual(lbl_scoped["labels"], ["催化剂(Catalyst)", "静默猎手"])

        # Unscoped labels -> aggregates non-default graphs (excludes default_db)
        lbl_all = asyncio.run(svc.graph_labels(game_code="", limit=10))
        self.assertEqual(lbl_all["labels"], ["催化剂(Catalyst)", "恶灵(Wraith)", "静默猎手"])

        # Snapshot default filters invalid_at IS NULL; include_historical=True includes historical edges
        snap_active = asyncio.run(svc.graph_snapshot(game_code="slay-the-spire", max_nodes=10, include_historical=False))
        self.assertEqual(len(snap_active["edges"]), 1)
        snap_hist = asyncio.run(svc.graph_snapshot(game_code="slay-the-spire", max_nodes=10, include_historical=True))
        self.assertEqual(len(snap_hist["edges"]), 2)

        # Unscoped snapshot respects max_nodes truncation
        snap_trunc = asyncio.run(svc.graph_snapshot(game_code="", max_nodes=1, include_historical=False))
        self.assertEqual(len(snap_trunc["nodes"]), 1)
        self.assertTrue(snap_trunc["is_truncated"])

    def test_v5_runtime_passes_explicit_cross_encoder(self):
        app_src = (SIDECAR_DIR / "app.py").read_text(encoding="utf-8")
        self.assertIn("cross_encoder=", app_src)
        self.assertIn("CrossEncoderClient", app_src)

    def test_v6_balanced_quota_diversity_and_single_rerank_cap(self):
        edges = [
            SimpleNamespace(
                uuid=f"e-{i}",
                name="HAS_SYSTEM",
                fact=f"通用义体关系描述 {i}",
                source_node_uuid=f"n-{i}",
                target_node_uuid=f"m-{i}",
                group_id="cyberpunk_2077",
                valid_at="2026-12-26T00:00:00+00:00",
                invalid_at=None,
                episodes=[f"ep-e-{i}"],
            )
            for i in range(20)
        ]
        pg_cands = [
            {"episode_uuid": "ep-a1", "source_key": "doc-a.txt", "content": "排位赛规则一"},
            {"episode_uuid": "ep-a2", "source_key": "doc-a.txt", "content": "排位赛规则二"},
            {"episode_uuid": "ep-a3", "source_key": "doc-a.txt", "content": "排位赛规则三"},
            {"episode_uuid": "ep-b1", "source_key": "doc-b.txt", "content": "进化护甲升级机制"},
            {"episode_uuid": "ep-c1", "source_key": "doc-c.txt", "content": "五大传奇职业定位"},
        ]
        seen_batch_sizes = []

        async def _fake_post(_url, headers, json, timeout):
            docs = json["input"]["documents"]
            seen_batch_sizes.append(len(docs))
            # Give edges slightly higher raw scores than chunks to verify chunk quota protection.
            results = []
            for idx, txt in enumerate(docs):
                score = 0.95 - idx * 0.001 if "通用义体" in txt else 0.80 - idx * 0.01
                results.append({"index": idx, "relevance_score": score})
            return {"output": {"results": results}}

        svc = GraphitiService(
            graphiti_client=_FakeGraphiti(edges=edges),
            falkor_client=_FakeFalkor(),
            reranker=AliyunReranker(api_key="test", post_fn=_fake_post),
        )
        res = asyncio.run(svc.search(query="Apex 排位 护甲 职业", group_ids=["apex_legends"], limit=10, pg_candidates=pg_cands))
        self.assertEqual(len(seen_batch_sizes), 1)
        self.assertLessEqual(seen_batch_sizes[0], 36)

        top6 = res["items"][:6]
        top6_chunks = [x for x in top6 if x["kind"] == "chunk"]
        top6_graphs = [x for x in top6 if x["kind"] != "chunk"]
        self.assertEqual(len(top6_chunks), 4)
        self.assertEqual(len(top6_graphs), 2)
        # All 3 distinct competitive PG documents must be represented in top chunks!
        self.assertEqual({x["source_key"] for x in top6_chunks}, {"doc-a.txt", "doc-b.txt", "doc-c.txt"})

        # Focused query counterexample: low-scoring irrelevant doc must NOT displace strong target doc chunks!
        async def _focused_post(_url, headers, json, timeout):
            docs = json["input"]["documents"]
            results = []
            for idx, txt in enumerate(docs):
                if "排位赛规则" in txt:
                    score = 0.90 - idx * 0.02
                elif "通用义体" in txt:
                    score = 0.70 - idx * 0.01
                else:
                    score = 0.15  # unrelated document
                results.append({"index": idx, "relevance_score": score})
            return {"output": {"results": results}}

        svc_focused = GraphitiService(
            graphiti_client=_FakeGraphiti(edges=edges[:4]),
            falkor_client=_FakeFalkor(),
            reranker=AliyunReranker(api_key="test", post_fn=_focused_post),
        )
        res_focused = asyncio.run(
            svc_focused.search(query="排位赛积分规则", group_ids=["apex_legends"], limit=6, pg_candidates=pg_cands)
        )
        focused_chunks = [x for x in res_focused["items"][:5] if x["kind"] == "chunk"]
        self.assertEqual({x["source_key"] for x in focused_chunks}, {"doc-a.txt"})

    # V1: PG candidate selection preserves pre-diversified rank #11, protects non-pre-diversified tail docs, and preserves RRF order
    def test_v1_pg_candidate_selection_order_floor_and_rrf(self):
        # 1) Pre-diversified PG top-20 (3 docs: top-2 of each first, then doc-a high-score chapters including target at rank #11/idx 10)
        pg_prediversified = [
            {"episode_uuid": "ep-a0", "source_key": "doc-a.txt", "content": "doc-a-ch0"},
            {"episode_uuid": "ep-a1", "source_key": "doc-a.txt", "content": "doc-a-ch1"},
            {"episode_uuid": "ep-b0", "source_key": "doc-b.txt", "content": "doc-b-ch0"},
            {"episode_uuid": "ep-b1", "source_key": "doc-b.txt", "content": "doc-b-ch1"},
            {"episode_uuid": "ep-c0", "source_key": "doc-c.txt", "content": "doc-c-ch0"},
            {"episode_uuid": "ep-c1", "source_key": "doc-c.txt", "content": "doc-c-ch1"},
            {"episode_uuid": "ep-a2", "source_key": "doc-a.txt", "content": "doc-a-ch2"},
            {"episode_uuid": "ep-a3", "source_key": "doc-a.txt", "content": "doc-a-ch3"},
            {"episode_uuid": "ep-a4", "source_key": "doc-a.txt", "content": "doc-a-ch4"},
            {"episode_uuid": "ep-a5", "source_key": "doc-a.txt", "content": "doc-a-ch5"},
            {"episode_uuid": "ep-a6", "source_key": "doc-a.txt", "content": "TARGET-RANK-11-ARMOR-AP"},
            {"episode_uuid": "ep-a7", "source_key": "doc-a.txt", "content": "doc-a-ch7"},
            {"episode_uuid": "ep-a8", "source_key": "doc-a.txt", "content": "doc-a-ch8"},
            {"episode_uuid": "ep-a9", "source_key": "doc-a.txt", "content": "doc-a-ch9"},
            {"episode_uuid": "ep-b2", "source_key": "doc-b.txt", "content": "doc-b-ch2"},
            {"episode_uuid": "ep-b3", "source_key": "doc-b.txt", "content": "doc-b-ch3"},
            {"episode_uuid": "ep-b4", "source_key": "doc-b.txt", "content": "doc-b-ch4"},
            {"episode_uuid": "ep-c2", "source_key": "doc-c.txt", "content": "doc-c-ch2"},
            {"episode_uuid": "ep-c3", "source_key": "doc-c.txt", "content": "doc-c-ch3"},
            {"episode_uuid": "ep-c4", "source_key": "doc-c.txt", "content": "doc-c-ch4"},
        ]
        edges = [
            SimpleNamespace(
                uuid=f"e-{i}",
                name="COUNTERS",
                fact=f"护甲穿透机制关系 {i}",
                source_node_uuid=f"n-{i}",
                target_node_uuid=f"m-{i}",
                group_id="helldivers_2",
                valid_at="2026-12-26T00:00:00+00:00",
                invalid_at=None,
                episodes=["ep-a6"],
            )
            for i in range(16)
        ]
        nodes = [
            SimpleNamespace(uuid=f"node-{i}", name=f"实体{i}", summary="护甲实体", group_id="helldivers_2")
            for i in range(8)
        ]
        seen_docs: list[list[str]] = []

        async def _rank_prediversified(_url, headers, json, timeout):
            docs = json["input"]["documents"]
            seen_docs.append(list(docs))
            results = []
            for idx, txt in enumerate(docs):
                if txt == "TARGET-RANK-11-ARMOR-AP":
                    score = 0.99
                elif txt.startswith("护甲穿透机制关系"):
                    score = 0.85 - idx * 0.001
                else:
                    score = 0.50 - idx * 0.005
                results.append({"index": idx, "relevance_score": score})
            return {"output": {"results": results}}

        svc = GraphitiService(
            graphiti_client=_FakeGraphiti(edges=edges, nodes=nodes),
            falkor_client=_FakeFalkor(),
            reranker=AliyunReranker(api_key="test", post_fn=_rank_prediversified),
        )
        res = asyncio.run(
            svc.search(query="武器穿透护甲部位", group_ids=["helldivers-2"], limit=10, pg_candidates=pg_prediversified)
        )
        self.assertEqual(len(seen_docs), 1)
        self.assertLessEqual(len(seen_docs[0]), 36)
        self.assertEqual(seen_docs[0][:16], [c["content"] for c in pg_prediversified[:16]])
        self.assertEqual(seen_docs[0][10], "TARGET-RANK-11-ARMOR-AP")
        self.assertIn("TARGET-RANK-11-ARMOR-AP", [it["text"] for it in res["items"][:5]])
        self.assertEqual(res["items"][0]["text"], "TARGET-RANK-11-ARMOR-AP")

        # 2) Non-pre-diversified 20-item counterexample: doc-a x18 + doc-b at #19 + doc-c at #20
        pg_skewed = [
            {"episode_uuid": f"ep-sa-{i}", "source_key": "doc-a.txt", "content": f"skew-a-{i}"}
            for i in range(18)
        ] + [
            {"episode_uuid": "ep-sb-0", "source_key": "doc-b.txt", "content": "skew-b-0"},
            {"episode_uuid": "ep-sc-0", "source_key": "doc-c.txt", "content": "skew-c-0"},
        ]
        seen_skewed: list[list[str]] = []

        async def _rank_skewed(_url, headers, json, timeout):
            docs = json["input"]["documents"]
            seen_skewed.append(list(docs))
            return {
                "output": {
                    "results": [{"index": idx, "relevance_score": 0.9 - idx * 0.01} for idx in range(len(docs))]
                }
            }

        svc_skewed = GraphitiService(
            graphiti_client=_FakeGraphiti(),
            falkor_client=_FakeFalkor(),
            reranker=AliyunReranker(api_key="test", post_fn=_rank_skewed),
        )
        asyncio.run(svc_skewed.search(query="多文档测试", group_ids=["helldivers-2"], limit=10, pg_candidates=pg_skewed))
        self.assertEqual(len(seen_skewed), 1)
        expected_skewed_16 = [f"skew-a-{i}" for i in range(14)] + ["skew-b-0", "skew-c-0"]
        self.assertEqual(seen_skewed[0], expected_skewed_16)

        # 3) RRF fallback counterexample: [A1, A2, B1, C1] preserves original input order (A2 stays ahead of B1 & C1)
        async def _broken_post(*args, **kwargs):
            raise RuntimeError("rerank timeout")

        pg_rrf = [
            {"episode_uuid": "ep-a1", "source_key": "doc-a.txt", "content": "chunk-A1"},
            {"episode_uuid": "ep-a2", "source_key": "doc-a.txt", "content": "chunk-A2"},
            {"episode_uuid": "ep-b1", "source_key": "doc-b.txt", "content": "chunk-B1"},
            {"episode_uuid": "ep-c1", "source_key": "doc-c.txt", "content": "chunk-C1"},
        ]
        svc_rrf = GraphitiService(
            graphiti_client=_FakeGraphiti(),
            falkor_client=_FakeFalkor(),
            reranker=AliyunReranker(api_key="test", post_fn=_broken_post),
        )
        rrf_res = asyncio.run(svc_rrf.search(query="降级排序", group_ids=["helldivers-2"], limit=4, pg_candidates=pg_rrf))
        self.assertTrue(rrf_res["rerank_degraded"])
        self.assertEqual([it["text"] for it in rrf_res["items"]], ["chunk-A1", "chunk-A2", "chunk-B1", "chunk-C1"])

    # V2: Grounded graph slot priority (defeats line-159 re-sort, not-chunks early return, noise fallbacks, and RRF)
    def test_v2_grounded_graph_priority_empty_chunks_fallbacks_and_rrf(self):
        # 1) Mixed main branch: EXACTLY 1 qualified grounded relationship (0.72 < entities 0.95/0.90) + high-scoring unkeyed entities
        mixed_ranked = [
            {"kind": "chunk", "text": "c1", "source_key": "doc-1.txt", "episode_uuid": "ep-c1", "score": 0.99},
            {"kind": "entity", "text": "E1: 故障机器人", "source_key": "", "episode_uuid": "", "score": 0.95},
            {"kind": "chunk", "text": "c2", "source_key": "doc-1.txt", "episode_uuid": "ep-c2", "score": 0.93},
            {"kind": "entity", "text": "E2: 充能球", "source_key": "", "episode_uuid": "", "score": 0.90},
            {"kind": "chunk", "text": "c3", "source_key": "doc-2.txt", "episode_uuid": "ep-c3", "score": 0.88},
            {"kind": "chunk", "text": "c4", "source_key": "doc-2.txt", "episode_uuid": "ep-c4", "score": 0.85},
            {"kind": "entity", "text": "E3: 集中", "source_key": "", "episode_uuid": "", "score": 0.80},
            {
                "kind": "relationship",
                "text": "集中属性增强充能球效果",
                "source_key": "",
                "episode_uuid": "ep-rel-1",
                "episode_uuids": ["ep-rel-1"],
                "score": 0.72,
            },
            {"kind": "chunk", "text": "c5", "source_key": "doc-3.txt", "episode_uuid": "ep-c5", "score": 0.60},
        ]
        # limit=5 (win=5, graph_quota=1): grounded relationship at index 1
        out5 = _select_balanced_results(mixed_ranked, 5)
        self.assertEqual(out5[1]["kind"], "relationship")
        self.assertEqual(out5[1]["episode_uuid"], "ep-rel-1")
        # limit=6/8/10 (win=6, graph_quota=2): index 1 MUST be grounded rel, index 5 MUST be top entity (defeats L159 re-sort)
        for lim in (6, 8, 10):
            out = _select_balanced_results(mixed_ranked, lim)
            self.assertEqual(out[1]["kind"], "relationship", f"limit={lim} displaced grounded rel from slot 1: {out}")
            self.assertEqual(out[1]["episode_uuid"], "ep-rel-1")
            self.assertEqual(out[5]["kind"], "entity", f"limit={lim} expected fallback top entity at slot 5: {out}")
            self.assertEqual(out[5]["text"], "E1: 故障机器人")

        # 2) chunks=[] pure graph early-return branch (limit=3/5/6): grounded relationships precede higher-scoring unkeyed entities
        pure_graph_ranked = [
            {"kind": "entity", "text": "E1", "source_key": "", "episode_uuid": "", "score": 0.92},
            {"kind": "entity", "text": "E2", "source_key": "", "episode_uuid": "", "score": 0.90},
            {"kind": "entity", "text": "E3", "source_key": "", "episode_uuid": "", "score": 0.88},
            {"kind": "entity", "text": "E4", "source_key": "", "episode_uuid": "", "score": 0.86},
            {
                "kind": "relationship",
                "text": "R1",
                "source_key": "",
                "episode_uuid": "ep-r1",
                "episode_uuids": ["ep-r1"],
                "score": 0.78,
            },
            {
                "kind": "relationship",
                "text": "R2",
                "source_key": "",
                "episode_uuid": "",
                "episode_uuids": ["ep-r2"],
                "score": 0.70,
            },
        ]
        for lim in (3, 5, 6):
            out_g = _select_balanced_results(pure_graph_ranked, lim)
            self.assertEqual([x["text"] for x in out_g[:2]], ["R1", "R2"], f"chunks=[] limit={lim} got {out_g}")
            self.assertEqual(out_g[2]["text"], "E1")

        # 3) Fallback counterexamples: low-score noise rel (< 0.35 * graph_top), entities-only, and empty-episodes rel
        low_score_ranked = [
            {"kind": "chunk", "text": "c1", "source_key": "doc-1.txt", "episode_uuid": "ep-c1", "score": 0.95},
            {"kind": "entity", "text": "E1", "source_key": "", "episode_uuid": "", "score": 0.90},
            {
                "kind": "relationship",
                "text": "NOISE-REL",
                "source_key": "",
                "episode_uuid": "ep-noise",
                "episode_uuids": ["ep-noise"],
                "score": 0.20,  # < 0.35 * 0.90 = 0.315
            },
        ]
        self.assertEqual(_select_balanced_results(low_score_ranked, 6)[1]["text"], "E1")

        entities_only_ranked = [
            {"kind": "chunk", "text": "c1", "source_key": "doc-1.txt", "episode_uuid": "ep-c1", "score": 0.95},
            {"kind": "entity", "text": "E1", "source_key": "", "episode_uuid": "", "score": 0.90},
        ]
        self.assertEqual(_select_balanced_results(entities_only_ranked, 6)[1]["text"], "E1")

        empty_ep_rel_ranked = [
            {"kind": "chunk", "text": "c1", "source_key": "doc-1.txt", "episode_uuid": "ep-c1", "score": 0.95},
            {"kind": "entity", "text": "E1", "source_key": "", "episode_uuid": "", "score": 0.90},
            {"kind": "relationship", "text": "UNGROUNDED-REL", "source_key": "", "episode_uuid": "", "episode_uuids": [], "score": 0.85},
        ]
        self.assertEqual(_select_balanced_results(empty_ep_rel_ranked, 6)[1]["text"], "E1")

        # 4) RRF fallback (rerank_degraded=True): raw RRF tie-break places "ent:..." before "rel:..."; items[1] MUST still be grounded rel
        async def _broken_post(*args, **kwargs):
            raise RuntimeError("dashscope down")

        edge_rrf = SimpleNamespace(
            uuid="r1",
            name="ENHANCES",
            fact="集中提高充能球效果",
            source_node_uuid="n1",
            target_node_uuid="n2",
            group_id="slay_the_spire",
            valid_at="2026-12-26T00:00:00+00:00",
            invalid_at=None,
            episodes=["ep-rel-rrf"],
        )
        node_rrf = SimpleNamespace(uuid="e1", name="充能球", summary="核心机制", group_id="slay_the_spire")
        svc_rrf = GraphitiService(
            graphiti_client=_FakeGraphiti(edges=[edge_rrf], nodes=[node_rrf]),
            falkor_client=_FakeFalkor(),
            reranker=AliyunReranker(api_key="test", post_fn=_broken_post),
        )
        rrf_out = asyncio.run(
            svc_rrf.search(
                query="故障机器人充能球",
                group_ids=["slay-the-spire"],
                limit=6,
                pg_candidates=[
                    {"episode_uuid": f"ep-c{i}", "source_key": "doc-1.txt", "content": f"正文段落{i}"}
                    for i in range(4)
                ],
            )
        )
        self.assertTrue(rrf_out["rerank_degraded"])
        self.assertEqual(rrf_out["items"][0]["kind"], "chunk")
        self.assertEqual(rrf_out["items"][1]["kind"], "relationship")
        self.assertEqual(rrf_out["items"][1]["episode_uuid"], "ep-rel-rrf")

    # V3: Multi-UUID episode_uuids output with backward-compatible episode_uuid and empty-episode handling
    def test_v3_relationship_episode_uuids_and_backward_compat(self):
        multi_edge = SimpleNamespace(
            uuid="e-multi",
            name="DROPS_FROM",
            fact="矿井木箱可掉落稀有物品",
            source_node_uuid="n1",
            target_node_uuid="n2",
            group_id="stardew_valley",
            valid_at="2026-12-26T00:00:00+00:00",
            invalid_at=None,
            episodes=["ep-old", "ep-reg"],
        )
        empty_edge = SimpleNamespace(
            uuid="e-empty",
            name="NOTES",
            fact="无来源旧边",
            source_node_uuid="n1",
            target_node_uuid="n3",
            group_id="stardew_valley",
            valid_at="2026-12-26T00:00:00+00:00",
            invalid_at=None,
            episodes=[],
        )
        svc = GraphitiService(
            graphiti_client=_FakeGraphiti(edges=[multi_edge, empty_edge], nodes=[]),
            falkor_client=_FakeFalkor(),
            reranker=None,
        )
        res = asyncio.run(svc.search(query="矿井木箱", group_ids=["stardew-valley"], limit=10, pg_candidates=[]))
        by_text = {it["text"]: it for it in res["items"]}
        self.assertEqual(by_text["矿井木箱可掉落稀有物品"]["episode_uuid"], "ep-old")
        self.assertEqual(by_text["矿井木箱可掉落稀有物品"]["episode_uuids"], ["ep-old", "ep-reg"])
        self.assertEqual(by_text["无来源旧边"]["episode_uuid"], "")
        self.assertEqual(by_text["无来源旧边"]["episode_uuids"], [])


if __name__ == "__main__":
    unittest.main()

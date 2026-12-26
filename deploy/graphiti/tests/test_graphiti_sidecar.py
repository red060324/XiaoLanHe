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
from engine import GraphitiService  # noqa: E402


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
        cfg = SidecarConfig.from_env({"XLH_GRAPHITI_API_KEY": secret})
        self.assertEqual(cfg.api_key, secret)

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


if __name__ == "__main__":
    unittest.main()

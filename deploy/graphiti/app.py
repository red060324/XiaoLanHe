"""FastAPI ASGI entrypoint for the XiaoLanHe Graphiti 1.0 + FalkorDB sidecar."""

from contextlib import asynccontextmanager
import logging
from typing import Any, Dict, List, Optional

from fastapi import Depends, FastAPI, Header, HTTPException, Query
from pydantic import BaseModel, Field

from adapters import (
    AliyunReranker,
    BatchedDashScopeEmbedder,
    call_llm_with_schema_retry,
)
from auth import validate_bearer_header
from config import SidecarConfig
from engine import GraphitiService
from schema import build_pydantic_entity_types

logging.basicConfig(level=logging.INFO, format="%(asctime)s %(levelname)s %(name)s: %(message)s")
logger = logging.getLogger("xlh.graphiti")


class _FalkorClientAdapter:
    def __init__(self, rdb: Any):
        self._rdb = rdb

    async def ping(self) -> bool:
        return bool(await self._rdb.connection.ping())

    async def info_memory(self) -> Any:
        return await self._rdb.connection.info("memory")

    async def list_graphs(self) -> List[str]:
        return list(await self._rdb.list_graphs())

    async def query(self, graph_name: str, cypher: str, params: Optional[Dict[str, Any]] = None) -> List[List[Any]]:
        g = self._rdb.select_graph(graph_name)
        res = await g.query(cypher, params or {})
        return list(res.result_set)

    async def close(self) -> None:
        await self._rdb.aclose()


def _build_runtime_service(cfg: SidecarConfig) -> tuple[GraphitiService, Any, _FalkorClientAdapter]:
    from falkordb.asyncio import FalkorDB
    from graphiti_core import Graphiti
    from graphiti_core.cross_encoder.client import CrossEncoderClient
    from graphiti_core.driver.falkordb_driver import FalkorDriver
    from graphiti_core.embedder.openai import OpenAIEmbedder, OpenAIEmbedderConfig
    from graphiti_core.llm_client.config import LLMConfig, ModelSize
    from graphiti_core.llm_client.llm_runtime import LLMRuntime, LLMTransport
    from graphiti_core.llm_client.openai_generic_client import OpenAIGenericClient
    from graphiti_core.prompts.models import Message

    class _DashScopeLLMClient(OpenAIGenericClient):
        async def _generate_response(
            self,
            messages: List[Message],
            response_model: Any = None,
            max_tokens: int = 8192,
            model_size: ModelSize = ModelSize.medium,
            *,
            model: Optional[str] = None,
        ) -> Dict[str, Any]:
            openai_messages = []
            for m in messages:
                cleaned = self._clean_input(m.content)
                if m.role in ("user", "system"):
                    openai_messages.append({"role": m.role, "content": cleaned})
            model_name = model or self.model or cfg.llm_model

            async def _invoke(req_kwargs: Dict[str, Any]) -> str:
                resp = await self.client.chat.completions.create(**req_kwargs)
                return resp.choices[0].message.content or ""

            return await call_llm_with_schema_retry(
                _invoke,
                model=model_name,
                messages=openai_messages,
                response_model=response_model,
                max_tokens=max_tokens,
                temperature=self.temperature,
                max_retries=cfg.llm_max_retries,
                backoff_seconds=0.5,
            )

    class _DashScopeEmbedderClient(OpenAIEmbedder):
        def __init__(self, embed_cfg: OpenAIEmbedderConfig):
            super().__init__(config=embed_cfg)
            self._batched = BatchedDashScopeEmbedder(
                self.client.embeddings.create,
                model=embed_cfg.embedding_model,
                embedding_dim=embed_cfg.embedding_dim,
            )

        async def create(self, input_data: Any) -> List[float]:
            return await self._batched.create(input_data)

        async def create_batch(self, input_data_list: List[str]) -> List[List[float]]:
            return await self._batched.create_batch(input_data_list)

    driver = FalkorDriver(host=cfg.falkordb_host, port=cfg.falkordb_port)
    llm_client = _DashScopeLLMClient(
        config=LLMConfig(
            api_key=cfg.llm_api_key,
            base_url=cfg.llm_base_url,
            model=cfg.llm_model,
            temperature=0.0,
            max_tokens=8192,
        ),
        structured_output_mode="json_schema",
    )
    transport = LLMTransport(llm_client, models=[cfg.llm_model])
    llm_runtime = LLMRuntime(model=transport.model(cfg.llm_model))
    embedder = _DashScopeEmbedderClient(
        OpenAIEmbedderConfig(
            api_key=cfg.embedding_api_key,
            base_url=cfg.embedding_base_url,
            embedding_model=cfg.embedding_model,
            embedding_dim=cfg.embedding_dim,
        )
    )
    class _NoopCrossEncoder(CrossEncoderClient):
        async def rank(self, query: str, passages: List[str]) -> List[tuple[str, float]]:
            return [(p, float(len(passages) - i)) for i, p in enumerate(passages)]

    reranker = AliyunReranker(
        api_key=cfg.rerank_api_key,
        model=cfg.rerank_model,
        url=cfg.rerank_url,
        timeout_seconds=cfg.rerank_timeout_seconds,
    )
    graphiti = Graphiti(
        graph_driver=driver,
        embedder=embedder,
        cross_encoder=_NoopCrossEncoder(),
        llm_runtime=llm_runtime,
        max_coroutines=cfg.max_coroutines,
    )
    falkor = _FalkorClientAdapter(FalkorDB(host=cfg.falkordb_host, port=cfg.falkordb_port))
    service = GraphitiService(
        graphiti_client=graphiti,
        falkor_client=falkor,
        reranker=reranker,
        entity_types=build_pydantic_entity_types(),
        bulk_batch_limit=cfg.bulk_batch_limit,
        max_coroutines=cfg.max_coroutines,
    )
    return service, graphiti, falkor


class IngestEpisodeItem(BaseModel):
    seq_index: int = 0
    name: str
    content: str
    source_description: str = ""
    reference_time: Optional[str] = None


class IngestRequest(BaseModel):
    game_code: str = ""
    source_type: str = "wiki_guide"
    mode: str = "bulk"
    episodes: List[IngestEpisodeItem] = Field(default_factory=list)


class SearchPGCandidate(BaseModel):
    episode_uuid: str = ""
    source_key: str = ""
    patch_version: str = ""
    heading_path: str = ""
    content: str
    attributes: Dict[str, str] = Field(default_factory=dict)


class SearchRequest(BaseModel):
    query: str
    group_ids: List[str] = Field(default_factory=list)
    limit: int = 10
    include_historical: bool = False
    pg_candidates: List[SearchPGCandidate] = Field(default_factory=list)


_state: Dict[str, Any] = {}


@asynccontextmanager
async def lifespan(_app: FastAPI):
    cfg = SidecarConfig.from_env()
    service, graphiti, falkor = _build_runtime_service(cfg)
    await graphiti.build_indices_and_constraints()
    _state["cfg"] = cfg
    _state["service"] = service
    _state["graphiti"] = graphiti
    _state["falkor"] = falkor
    logger.info("graphiti sidecar ready model=%s falkordb=%s:%d", cfg.llm_model, cfg.falkordb_host, cfg.falkordb_port)
    try:
        yield
    finally:
        if service.reranker is not None:
            await service.reranker.aclose()
        await falkor.close()
        await graphiti.close()


app = FastAPI(title="XiaoLanHe Graphiti Sidecar", lifespan=lifespan)


def _require_auth(authorization: Optional[str] = Header(default=None)) -> None:
    cfg: SidecarConfig = _state["cfg"]
    if not validate_bearer_header(authorization, cfg.api_key):
        raise HTTPException(status_code=401, detail="unauthorized")


@app.get("/health")
async def health() -> Dict[str, Any]:
    svc: Optional[GraphitiService] = _state.get("service")
    if svc is None:
        raise HTTPException(status_code=503, detail="initializing")
    try:
        return await svc.health()
    except Exception as exc:
        logger.warning("health check failed: %s", type(exc).__name__)
        raise HTTPException(status_code=503, detail="falkordb unavailable")


@app.post("/v1/episodes/ingest", dependencies=[Depends(_require_auth)])
async def ingest(req: IngestRequest) -> Dict[str, Any]:
    from graphiti_core.nodes import EpisodeType

    svc: GraphitiService = _state["service"]
    eps = [
        {
            "seq_index": item.seq_index,
            "name": item.name,
            "content": item.content,
            "source_description": item.source_description,
            "reference_time": item.reference_time,
            "source": EpisodeType.text,
        }
        for item in req.episodes
    ]
    return await svc.ingest_episodes(
        game_code=req.game_code,
        source_type=req.source_type,
        mode=req.mode,
        episodes=eps,
    )


@app.delete("/v1/episodes/{episode_uuid}", dependencies=[Depends(_require_auth)])
async def delete_episode(episode_uuid: str, game_code: str = Query(default="")) -> Dict[str, Any]:
    svc: GraphitiService = _state["service"]
    try:
        return await svc.delete_episode(episode_uuid=episode_uuid, game_code=game_code)
    except KeyError:
        raise HTTPException(status_code=404, detail="episode not found")
    except Exception as exc:
        if "not found" in str(exc).lower():
            raise HTTPException(status_code=404, detail="episode not found")
        raise HTTPException(status_code=502, detail="episode delete failed")


@app.post("/v1/search", dependencies=[Depends(_require_auth)])
async def search(req: SearchRequest) -> Dict[str, Any]:
    svc: GraphitiService = _state["service"]
    pg_items = [item.model_dump() for item in req.pg_candidates]
    return await svc.search(
        query=req.query,
        group_ids=req.group_ids,
        limit=req.limit,
        include_historical=req.include_historical,
        pg_candidates=pg_items,
    )


@app.get("/v1/graph/labels", dependencies=[Depends(_require_auth)])
async def graph_labels(
    game_code: str = Query(default=""),
    limit: int = Query(default=200, ge=1, le=500),
) -> Dict[str, Any]:
    svc: GraphitiService = _state["service"]
    return await svc.graph_labels(game_code=game_code, limit=limit)


@app.get("/v1/graph/snapshot", dependencies=[Depends(_require_auth)])
async def graph_snapshot(
    label: str = Query(default="*"),
    game_code: str = Query(default=""),
    max_depth: int = Query(default=2, ge=1, le=3),
    max_nodes: int = Query(default=200, ge=1, le=1000),
    include_historical: bool = Query(default=False),
) -> Dict[str, Any]:
    svc: GraphitiService = _state["service"]
    return await svc.graph_snapshot(
        label=label,
        game_code=game_code,
        max_depth=max_depth,
        max_nodes=max_nodes,
        include_historical=include_historical,
    )

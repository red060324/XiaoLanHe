"""Configuration loader with fail-fast validation for the Graphiti sidecar."""

from dataclasses import dataclass
import os
from typing import Mapping, Optional

MIN_API_KEY_LEN = 32


@dataclass(frozen=True)
class SidecarConfig:
    api_key: str
    falkordb_host: str = "falkordb"
    falkordb_port: int = 6379
    llm_base_url: str = ""
    llm_api_key: str = ""
    llm_model: str = "qwen3.8-flash"
    embedding_base_url: str = ""
    embedding_api_key: str = ""
    embedding_model: str = "qwen3.7-text-embedding-flash"
    embedding_dim: int = 1024
    rerank_url: str = "https://dashscope.aliyuncs.com/api/v1/services/rerank/text-rerank/text-rerank"
    rerank_api_key: str = ""
    rerank_model: str = "qwen3-rerank"
    rerank_timeout_seconds: float = 2.5
    max_coroutines: int = 4
    llm_max_retries: int = 2
    bulk_batch_limit: int = 3

    @classmethod
    def from_env(cls, env: Optional[Mapping[str, str]] = None) -> "SidecarConfig":
        src = os.environ if env is None else env
        api_key = (src.get("XLH_GRAPHITI_API_KEY") or "").strip()
        if len(api_key) < MIN_API_KEY_LEN:
            raise ValueError(
                f"XLH_GRAPHITI_API_KEY is required and must be at least {MIN_API_KEY_LEN} characters"
            )
        llm_base_url = (src.get("GRAPHITI_LLM_BASE_URL") or src.get("XLH_LIGHTRAG_LLM_BASE_URL") or "").strip()
        llm_api_key = (src.get("GRAPHITI_LLM_API_KEY") or src.get("XLH_LIGHTRAG_LLM_API_KEY") or "").strip()
        llm_model = (src.get("GRAPHITI_LLM_MODEL") or src.get("XLH_LIGHTRAG_LLM_MODEL") or "qwen3.8-flash").strip()
        emb_base_url = (src.get("GRAPHITI_EMBEDDING_BASE_URL") or llm_base_url).strip()
        emb_api_key = (src.get("GRAPHITI_EMBEDDING_API_KEY") or llm_api_key).strip()
        emb_model = (
            src.get("GRAPHITI_EMBEDDING_MODEL")
            or src.get("XLH_LIGHTRAG_EMBEDDING_MODEL")
            or "qwen3.7-text-embedding-flash"
        ).strip()
        emb_dim = int(src.get("GRAPHITI_EMBEDDING_DIM") or "1024")
        rerank_api_key = (src.get("GRAPHITI_RERANK_API_KEY") or llm_api_key).strip()
        rerank_model = (src.get("GRAPHITI_RERANK_MODEL") or "qwen3-rerank").strip()
        rerank_timeout = float(src.get("GRAPHITI_RERANK_TIMEOUT_SECONDS") or "2.5")
        max_coroutines = max(1, min(int(src.get("GRAPHITI_MAX_COROUTINES") or "4"), 4))
        llm_max_retries = max(0, min(int(src.get("GRAPHITI_LLM_MAX_RETRIES") or "2"), 5))
        bulk_batch_limit = max(1, min(int(src.get("GRAPHITI_BULK_BATCH_LIMIT") or "3"), 3))
        return cls(
            api_key=api_key,
            falkordb_host=(src.get("FALKORDB_HOST") or "falkordb").strip(),
            falkordb_port=int(src.get("FALKORDB_PORT") or "6379"),
            llm_base_url=llm_base_url,
            llm_api_key=llm_api_key,
            llm_model=llm_model,
            embedding_base_url=emb_base_url,
            embedding_api_key=emb_api_key,
            embedding_model=emb_model,
            embedding_dim=emb_dim,
            rerank_url=(
                src.get("GRAPHITI_RERANK_URL")
                or "https://dashscope.aliyuncs.com/api/v1/services/rerank/text-rerank/text-rerank"
            ).strip(),
            rerank_api_key=rerank_api_key,
            rerank_model=rerank_model,
            rerank_timeout_seconds=rerank_timeout,
            max_coroutines=max_coroutines,
            llm_max_retries=llm_max_retries,
            bulk_batch_limit=bulk_batch_limit,
        )

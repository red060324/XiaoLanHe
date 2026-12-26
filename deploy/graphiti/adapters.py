"""DashScope LLM/Embedder/Reranker adapters and Graphiti helper functions."""

import asyncio
import json
from typing import Any, Callable, Dict, Iterable, List, Optional, Sequence, Tuple

HISTORICAL_QUERY_KEYWORDS = (
    "以前",
    "改版前",
    "改版之前",
    "旧版",
    "旧版本",
    "改动前",
    "削弱前",
    "加强前",
    "历史版本",
    "之前版本",
    "previous patch",
    "before nerf",
    "before buff",
    "before rework",
    "old version",
    "patch history",
    "used to",
)


def normalize_group_id(game_code: Optional[str]) -> str:
    slug = (game_code or "").strip().lower()
    if not slug:
        return "global"
    return slug.replace("-", "_")


def is_historical_query(query: str) -> bool:
    lower = (query or "").strip().lower()
    if not lower:
        return False
    return any(kw in lower for kw in HISTORICAL_QUERY_KEYWORDS)


def is_schema_echo(payload: Any, required_fields: Sequence[str] = ()) -> bool:
    """Detect Qwen json_schema / json_object responses that echo JSON Schema metadata."""
    if not isinstance(payload, dict):
        return True
    if "properties" in payload and payload.get("type") == "object":
        if not required_fields or any(f not in payload for f in required_fields):
            return True
    return False


def build_llm_request_kwargs(
    *,
    model: str,
    messages: List[Dict[str, str]],
    response_format: Dict[str, Any],
    max_tokens: int = 8192,
    temperature: float = 0.0,
) -> Dict[str, Any]:
    """Construct DashScope OpenAI-compatible chat completion kwargs with thinking disabled."""
    return {
        "model": model,
        "messages": messages,
        "max_tokens": max_tokens,
        "temperature": temperature,
        "response_format": response_format,
        "extra_body": {"enable_thinking": False},
    }


def build_json_schema_response_format(response_model: Any) -> Dict[str, Any]:
    if response_model is None:
        return {"type": "json_object"}
    schema = response_model.model_json_schema() if hasattr(response_model, "model_json_schema") else {}
    return {
        "type": "json_schema",
        "json_schema": {
            "name": getattr(response_model, "__name__", "structured_response"),
            "schema": schema,
        },
    }


async def call_llm_with_schema_retry(
    invoke_fn: Callable[[Dict[str, Any]], Any],
    *,
    model: str,
    messages: List[Dict[str, str]],
    response_model: Any = None,
    max_tokens: int = 8192,
    temperature: float = 0.0,
    max_retries: int = 2,
    backoff_seconds: float = 0.0,
) -> Dict[str, Any]:
    """Invoke DashScope LLM with enable_thinking=False, json_schema, and bounded retry on schema echo/validation error."""
    response_format = build_json_schema_response_format(response_model)
    required_fields: List[str] = []
    if response_model is not None and hasattr(response_model, "model_fields"):
        required_fields = [
            name for name, field in response_model.model_fields.items() if getattr(field, "is_required", lambda: False)()
        ]

    last_err: Optional[Exception] = None
    attempts = max(1, max_retries + 1)
    for attempt in range(attempts):
        req_kwargs = build_llm_request_kwargs(
            model=model,
            messages=messages,
            response_format=response_format,
            max_tokens=max_tokens,
            temperature=temperature,
        )
        try:
            raw = await invoke_fn(req_kwargs)
            if isinstance(raw, str):
                parsed = json.loads(raw)
            elif isinstance(raw, dict):
                parsed = raw
            else:
                raise ValueError(f"unexpected LLM output type: {type(raw).__name__}")

            if is_schema_echo(parsed, required_fields):
                raise ValueError("LLM echoed JSON Schema instead of instance payload")

            if response_model is not None:
                if hasattr(response_model, "model_validate"):
                    response_model.model_validate(parsed)
                else:
                    response_model(**parsed)
            return parsed
        except Exception as exc:
            last_err = exc
            if attempt + 1 < attempts and backoff_seconds > 0:
                await asyncio.sleep(backoff_seconds * (2 ** attempt))
    assert last_err is not None
    raise RuntimeError(f"DashScope structured output failed after {attempts} attempts: {last_err}") from last_err


class BatchedDashScopeEmbedder:
    """DashScope embedder enforcing explicit dimensions=1024 and batch size <= 10."""

    MAX_BATCH_SIZE = 10

    def __init__(self, create_embeddings_fn: Callable[..., Any], model: str, embedding_dim: int = 1024):
        self._create_embeddings_fn = create_embeddings_fn
        self.model = model
        self.embedding_dim = embedding_dim

    async def create(self, input_data: Any) -> List[float]:
        result = await self._create_embeddings_fn(
            input=input_data,
            model=self.model,
            dimensions=self.embedding_dim,
        )
        return list(result.data[0].embedding[: self.embedding_dim])

    async def create_batch(self, input_data_list: Sequence[str]) -> List[List[float]]:
        if not input_data_list:
            return []
        out: List[List[float]] = []
        items = list(input_data_list)
        for i in range(0, len(items), self.MAX_BATCH_SIZE):
            batch = items[i : i + self.MAX_BATCH_SIZE]
            result = await self._create_embeddings_fn(
                input=batch,
                model=self.model,
                dimensions=self.embedding_dim,
            )
            out.extend(list(e.embedding[: self.embedding_dim]) for e in result.data)
        return out


class AliyunReranker:
    """DashScope qwen3-rerank client with bounded timeout and persistent HTTP client; raises on error for fail-open RRF."""

    MAX_PASSAGE_CHARS = 800

    def __init__(
        self,
        *,
        api_key: str,
        model: str = "qwen3-rerank",
        url: str = "https://dashscope.aliyuncs.com/api/v1/services/rerank/text-rerank/text-rerank",
        timeout_seconds: float = 2.5,
        post_fn: Optional[Callable[..., Any]] = None,
    ):
        self.api_key = api_key
        self.model = model
        self.url = url
        self.timeout_seconds = timeout_seconds
        self._post_fn = post_fn
        self._client: Any = None

    async def aclose(self) -> None:
        if self._client is not None:
            await self._client.aclose()
            self._client = None

    async def _get_client(self) -> Any:
        if self._client is None:
            import httpx

            self._client = httpx.AsyncClient(
                timeout=self.timeout_seconds,
                limits=httpx.Limits(max_connections=8, max_keepalive_connections=4),
            )
        return self._client

    async def rank(self, query: str, passages: List[str]) -> List[Tuple[str, float]]:
        if not passages:
            return []
        scored: List[Tuple[str, float]] = []
        for offset in range(0, len(passages), 50):
            batch = passages[offset : offset + 50]
            trimmed_batch = [p[: self.MAX_PASSAGE_CHARS] for p in batch]
            payload = {
                "model": self.model,
                "input": {"query": query, "documents": trimmed_batch},
                "parameters": {"return_documents": False, "top_n": len(trimmed_batch)},
            }
            headers = {
                "Authorization": f"Bearer {self.api_key}",
                "Content-Type": "application/json",
            }
            if self._post_fn is not None:
                data = await self._post_fn(self.url, headers=headers, json=payload, timeout=self.timeout_seconds)
            else:
                client = await self._get_client()
                resp = await client.post(self.url, headers=headers, json=payload)
                resp.raise_for_status()
                data = resp.json()

            results = data.get("output", {}).get("results", [])
            seen = set()
            for item in results:
                idx = int(item["index"])
                if 0 <= idx < len(batch):
                    seen.add(idx)
                    scored.append((batch[idx], float(item["relevance_score"])))
            for idx, passage in enumerate(batch):
                if idx not in seen:
                    scored.append((passage, 0.0))
        scored.sort(key=lambda x: x[1], reverse=True)
        return scored


def parse_redis_info_rss_bytes(info_text: str) -> int:
    """Extract used_memory_rss from Redis/FalkorDB INFO memory output."""
    for raw_line in (info_text or "").splitlines():
        line = raw_line.strip()
        if line.startswith("used_memory_rss:"):
            _, _, val = line.partition(":")
            try:
                return int(val.strip())
            except ValueError:
                return 0
    return 0


def fuse_rrf_candidates(candidates: Sequence[Dict[str, Any]], k: int = 60) -> List[Dict[str, Any]]:
    """Deterministic Reciprocal Rank Fusion fallback when qwen3-rerank fails or times out."""
    by_channel: Dict[str, List[Dict[str, Any]]] = {}
    for item in candidates:
        channel = str(item.get("_channel") or item.get("kind") or "default")
        by_channel.setdefault(channel, []).append(item)

    scores: Dict[str, float] = {}
    best_item: Dict[str, Dict[str, Any]] = {}
    for ch_items in by_channel.values():
        for rank, item in enumerate(ch_items, start=1):
            key = str(item.get("_dedupe_key") or f"{item.get('kind')}:{item.get('text','')[:120]}")
            scores[key] = scores.get(key, 0.0) + 1.0 / (k + rank)
            if key not in best_item:
                best_item[key] = dict(item)

    ordered = sorted(best_item.items(), key=lambda kv: (-scores[kv[0]], kv[0]))
    out: List[Dict[str, Any]] = []
    for key, item in ordered:
        clean = {kk: vv for kk, vv in item.items() if not kk.startswith("_")}
        clean["score"] = round(scores[key], 6)
        out.append(clean)
    return out

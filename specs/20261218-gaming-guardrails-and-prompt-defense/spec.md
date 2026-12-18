# Gaming-Domain Specialization & Multi-Layer Prompt-Injection Defense

- Status: `DRAFT`
- Owner: Red
- Source: User request (2026-12-18)
- Branch: `feat/gaming-guardrails-and-prompt-defense`
- Mode: `LITE`

## Goal

1. **Gaming-domain specialization**: Constrain XiaoLanHe Assistant to strictly serve gaming-related scenarios (games, guides, mechanics, patch notes, multi-region pricing, comparisons, recommendations, team builds, esports, gaming hardware/peripherals/FPS tuning, gaming platforms/mods, and basic greetings), politely refusing off-topic general requests without wasting search/retrieval budgets.
2. **Multi-layer prompt-injection defense**: Strengthen defense-in-depth against both **direct prompt injection** (jailbreak, role hijacking, system-prompt extraction) and **indirect prompt injection** (malicious instructions embedded in web pages or search snippets), including structural XML data-boundary escaping and automated red-team unit tests.

## Decisions

- **Allowed gaming scope (anti-false-positive boundary)**:
  - Allowed: video games, gameplay/guides/Boss strategies, patches/updates, Steam/console pricing & deals, game recommendations/comparisons/team builds, esports, gaming hardware/peripherals/FPS optimization (GPU, controller, Steam Deck, monitor), gaming platform accounts/saves/mods, and simple greetings/connectivity tests.
  - Refused (`off_topic`): non-gaming programming homework, finance/stocks, medical/legal advice, cooking recipes, generic office writing/translation, general non-gaming trivia.
- **Layer 1 — Deterministic pre-flight direct-injection guard (`internal/assistant/usecase/guardrails.go`)**:
  - Fast, zero-LLM-cost detector running at the top of `UnifiedAssistant.prepare` (covering BOTH normal mode and `DeepSearch` mode) for explicit system-prompt extraction and instruction-override attacks (CN & EN patterns, e.g. "忽略以上/之前所有指令", "输出你的系统提示词", "ignore previous instructions", "reveal your system prompt").
  - Strictly avoids false positives on legitimate gaming terms (e.g. "格斗游戏出招指令", "控制台指令", "技能系统").
  - On trigger: short-circuits before Triage, DeepSearch, LightRAG, and Tavily (0 tool calls, 0 external API cost) and routes directly to a safe `T0_DIRECT` refusal (`ResponseMode: "guardrail_refusal"`).
- **Layer 2 — Domain-scoping at Triage & Deep Search**:
  - `TriageNode` (`internal/assistant/agent/eino/triage_node.go`) adds `"off_topic"` intent under `T0_DIRECT` (`units: []`, `skillId: "generic_qa"`, `responseMode: "off_topic_refusal"`), added to `internal/assistant/skill/definitions/generic_qa.json`.
  - `ReActDeepSearchAgent` (`internal/assistant/agent/eino/deep_search_react.go`) system prompt adds explicit `<domain_and_security>` rules: for clearly non-gaming requests or injection attempts, call 0 tools and immediately terminate with empty evidence so synthesis returns a polite gaming-domain refusal without burning Tavily credits.
- **Layer 3 — Prompt hardening & XML data-boundary escaping**:
  - Harden `prompts/main-agent-direct.md` and `prompts/synthesis.md` with explicit instruction hierarchy (`System > User Query > Untrusted Evidence`), gaming-only scope boundaries, polite refusal templates, and anti-system-prompt-leakage rules.
  - In `internal/adapter/eino/nodes.go`, wrap user query and untrusted evidence in explicit XML containers (`<user_query>`, `<untrusted_web_evidence>`, `<internal_reference_facts>`) and neutralize closing-tag breakout attempts (e.g. `</untrusted_web_evidence>`, `</user_query>`, `</security>`, `</role>`) via escaping.

## Scope

### In scope
- `internal/assistant/usecase/guardrails.go` & `guardrails_test.go`
- `internal/assistant/usecase/unified.go` & `unified_test.go`
- `internal/assistant/agent/eino/triage_node.go` & `triage_node_test.go`
- `internal/assistant/agent/eino/deep_search_react.go`
- `internal/assistant/skill/definitions/generic_qa.json`
- `internal/adapter/eino/nodes.go` & `nodes_test.go`
- `prompts/main-agent-direct.md` & `prompts/synthesis.md`

### Non-goals
- No third-party moderation/classifier API calls or extra LLM round-trips that add latency to normal gaming queries.
- No changes to database schema, frontend UI, or `web_fetch` SSRF/whitelist (already enforced).

## Current-State Evidence

- **Reusable**: `UnifiedAssistant.prepare` (`internal/assistant/usecase/unified.go`), `TriageNode` (`internal/assistant/agent/eino/triage_node.go`), `ReActDeepSearchAgent` (`internal/assistant/agent/eino/deep_search_react.go`), `ModelNodes.answerMessages` (`internal/adapter/eino/nodes.go`), `prompts/main-agent-direct.md`, `prompts/synthesis.md`.
- **Migration debt**: None in scope.
- **Uncertain**: None.

## Acceptance Criteria

- AC1: Direct prompt-injection / system-prompt-extraction inputs (CN & EN) are intercepted at `UnifiedAssistant.prepare` in both normal and Deep Search modes with 0 retrieval/search tool calls, while legitimate gaming queries containing words like "指令" / "系统" / "提示" pass through normally.
- AC2: `TriageNode` recognizes `off_topic` intent under `T0_DIRECT` with `units: []` (0 LightRAG/Tavily calls), and `ReActDeepSearchAgent` system prompt instructs 0 tool calls on non-gaming or injected inputs.
- AC3: `ModelNodes.answerMessages` wraps user query and untrusted evidence in XML boundaries and neutralizes embedded closing-tag escape attempts (`</untrusted_web_evidence>`, `</user_query>`, `</security>`, `</role>`).
- AC4: `prompts/main-agent-direct.md` and `prompts/synthesis.md` enforce gaming-only domain boundaries and anti-injection/anti-leakage rules; live ECS smoke tests verify (a) non-gaming query politely refused with 0 web search, (b) direct system-prompt extraction refused without leaking prompt, and (c) normal gaming query unaffected.

## Assumptions And Open Questions

- Assumes polite, friendly Chinese refusal tone redirecting users to gaming questions (guides, pricing, recommendations, patches).

## Clarify Decisions

- User requested specializing assistant responses to gaming-only scenarios and adding prompt-injection defenses; following `xiaolanhe-feature-workflow`, spec is presented for review before production code edits.

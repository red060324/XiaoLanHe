# AI 助手链路与评测体系第一轮定向优化（P0+P1）

- Format: 2
- Status: READY
- Mode: FULL
- Risk: normal
- Branch: feat/assistant-rag-eval-opt-v1
- Base: fd4f0448f60c6daa86305c8b582651d1d921b401
- Owner: Antigravity

## 目标与边界

基于 2026-12-23 在杭州 ECS 实跑 24 题黄金基线（`baseline-v1`，`runId=1..7`，永久保留在 `/admin/eval`）暴露的 6 项真实生产缺陷（[research.md](research.md) `R1`–`R6`），按用户确认的 P0+P1 全量优化范围（`U1`–`U2`），在零 Schema 迁移、零 HTTP 契约改动、零新增容器、保持助手严格只读的前提下，完成以下定向优化并在上线后以 `baseline-v2` 复跑 24 题黄金集产出前后对比证据：

- **做**：
  1. **P0-1 只读能力边界显式拒答（`readonly_refusal`）**：扩展 `internal/assistant/agent/eino/triage_node.go`（`<tier_rules>` 显式豁免具体游戏名的写操作请求、`<output_contract>`、`normalizeTriageDecision`）与 `prompts/main-agent-direct.md`，将代领优惠券、下单支付、发帖/改帖/删评等站内写操作请求路由至 `tier=T0_DIRECT, intent=readonly_action, skillId=generic_qa, responseMode=readonly_refusal, units=[]`，礼貌说明小蓝盒助手仅支持只读问答并指引用户前往对应页面自助操作；绝不误伤正常 `off_topic_refusal` 与 `guardrail_refusal`。
  2. **P0-2 `SourceForum` 社区帖子召回打通**：在 `TriageNode` 提示词对「玩家评价/口碑/值不值得买/优缺点/社区讨论」类问题要求 `sources` 包含 `"forum"`，并在 `normalizeTriageDecision` 综合检查用户原句、`d.ResolvedQuery` 与 `u.Text` 自动补入 `entity.SourceForum`；在 `internal/assistant/agent/eino/retrievers.go` 的 `ForumAdapter.SearchForum` 对空输入直接返回空、截断查询与拆词 `<=100` runes、最多执行 3 次有界查询（对纯停用词不发回退、与原查询去重、发第 2/3 次前检查 `ctx.Err()` 并在超时时保留已有部分命中）、按 `post.ID` 去重返回最多 `limit` 条。
  3. **P0-3 LightRAG 跨游戏串台过滤（二阶段 `SourceKey` 联动）**：在 `internal/knowledge/usecase/service.go` 的 `Service.Search` 中，当请求指定 `GameCode` 时向 provider 扩取最多 `min(in.Limit*2, 10)` 条候选，两遍扫描 `Game-Code:` 信封头与 `ev.SourceKey`：收集 `matchedSources`（匹配 `GameCode`）与 `conflictSources`（明确标注为其他 `Game-Code`），剔除信封头或 `SourceKey` 命中 `conflictSources` 的串台 chunk/续片/entity/relationship，按「`matchedSources` 优先、无冲突图谱补充」返回最多 `in.Limit` 条；`GameCode == ""` 时保持原行为零回归。
  4. **P0-4 T3 推荐硬约束强制命中站内目录与轮次约束解析**：
     - 在 `internal/catalog/usecase/service.go` 的 `DetailedSearchInput` 增补默认 `false` 的可选字段 `MatchSummary`（仅当 `MatchSummary=true` 且 `ResolveDisambiguation` 无命中时按简介/平台/中英类型同义词召回带完整价格与平台的目录游戏，且仅在无具体类型关键词的泛推荐时兜底返回前 `limit` 款，零影响 T1 精确消歧）。
     - 在 `TriageNode`（`<tier_rules>`、`<output_contract>` 可选 `constraintOverrides` 与 `normalizeTriageDecision`）确保 `T3_PLANNING`（`recommend_games`）包含 `SourceCatalog`，并对用户原句中显式预算（如 `100元以内`/`预算100` → `MaxPriceMinor=10000, Currency="CNY"`）与平台（`PC`/`Switch`/`PS5` 等）提供确定性回退解析填充 `decision.ConstraintOverrides`。
     - 在 `UnifiedAssistant` T3 `recommend_games` 阶段，若 `len(outcome.CatalogGames) == 0`，以截断至 `<=100` runes 的查询和有界 `CatalogTimeout`（失败 best-effort 不阻断网页推荐）调用 `a.catalog.SearchDetailed(..., MatchSummary: true, Limit: 10)`，经 `evidenceStore.Add` 注册证据、初始化 `outcome.EvidenceBySlug` 并填充 `outcome.CatalogGames`/`request.Evidence`，再执行 `EvaluateCatalogCandidates` 硬约束过滤。
  5. **P1-5 T4 深度搜索证据 Top-K 裁剪与 Judge 5000-rune 端到端防误判**：
     - 在 `UnifiedAssistant` 的 `T4_DEEP_SEARCH` 合成前，依据 `input.Message` 时效关键词推导 `preferRecent` 并传入 `a.currentTime()`，先按规范化 URL 去重，再复用 `RankAndCapWebEvidenceWithFreshness` 保留站内证据（`catalog`/`forum`/`lightrag` 最多 6 条）+ 高权威网页证据（最多 14 条，单域名上限 3 条），总合成证据上限 `<= 20` 条。
     - 在 `internal/admineval/usecase/service.go` 将未截断的 `judgeOutput` 透传给 `s.judge.Judge(...)`（`item.OutputPreview` 仍维持 `MaxOutputPreviewRunes=4000` 入库上限），由 `internal/admineval/repository/runtime/runners.go` 的 `EinoJudgeRunner` 统一执行 `5000` runes 截断并在超长时附加显式截断提示，彻底消除 4000+ 字完整回答被误判「半路中断」。
  6. **P1-6 L3 偏好标签中英规范化 + 裁判时间/类型感知 + 黄金探针校准**：
     - 在 `internal/assistant/agent/eino/preference_extractor.go` 增补标准词典提示与确定性中英同义词归一化（`恐怖->horror`、`大型RPG/角色扮演->rpg`、`肉鸽->roguelike`、`魂类->soulslike`、`双人合作->co-op`、`PC/Switch/PS5` 小写规范化等）、保留未知合法标签小写、去重并裁剪每数组 `<= 6` 项。
     - 在 `internal/admineval/repository/runtime/runners.go` 的 `EinoJudgeRunner` 注入当前日期（含可测时钟 `WithClock`）并按 `CaseType`（`assistant_e2e`、`kb_recall`、`web_extract`、`preference_extract`）定制裁判系统提示词。
     - 校准 `internal/admineval/golden/cases.go`：`golden-web-01` 换为 `source_authority.go` 已登记的一级官方站 `https://store.steampowered.com/app/2358720/Black_Myth_Wukong/`（`MinChars: 120`, 关键词 `["Black Myth", "Wukong"]`），`golden-web-03` 换为实测确认的国内纯 SPA 空壳页 `https://www.heishenhua.com/`（标题同步更新为纯 SPA 空壳识别探针，`expectedErrorClass="empty_shell"`）；在 `cmd/eval-live` 的 `evalServiceAPI` 增补 `UpdateCase` 并支持独立可选 `--sync-golden` 参数（默认 `--seed` 不覆盖既有自定义用例）；**完整保留生产 `baseline-v1` (`runId=1..7`) 历史批次不删不改**，部署后以 `baseline-v2` 复跑并对比。
- **不做**：不删除或篡改 `baseline-v1`（`runId=1..7`）及任何历史评测记录；不赋予助手任何写权限（领券/下单/发帖）；不做 PostgreSQL Schema 迁移；不改动 LightRAG 存储结构或直连其数据库；不改动 `/api/chat`、`/api/admin/eval/*` 或 `/api/community/*` HTTP 契约与前端；不改动 `deploy/docker-compose.ecs-2g.yml` 5 容器及 `mem_limit`。

## 最小范围

|I|类型|来源|行为|删除后果|更小替代|确认|
|---|---|---|---|---|---|---|
|I1|USER|U1 U2 R1|在 `TriageNode`（含具体游戏名写操作豁免）与 `prompts/main-agent-direct.md` 增补 `readonly_refusal` 分类与话术，保持 `off_topic_refusal` 与 `guardrail_refusal` 零回归|领券/下单等只读边界请求继续被误判为「非游戏问题」（Judge 相关性 1/5）|无更小替代（`TriageNode` 与 DirectPrompt 均缺失只读拒答分支）|-|
|I2|USER|U1 U2 R2|在 `TriageNode` 对口碑/评价类问题（检查原句/`ResolvedQuery`/`u.Text`）纳入 `forum` 源，并在 `ForumAdapter.SearchForum` 增补空输入保护、`<=100` runes 截断、最多 3 次有界拆词回退（超时保留部分命中）与去重|已导入的 125 篇社区评测在问答中持续 0 召回，社区内容与 AI 助手脱节|仅在 `ForumAdapter` 做有界回退查询，零改社区 SQL 与 HTTP 接口|-|
|I3|USER|U1 U2 R3|在 `knowledge.Service.Search` 按 `Game-Code:` 信封头与 `SourceKey` 二阶段过滤剔除跨游戏冲突 chunk/续片/entity/relationship（指定 `GameCode` 时扩取至多 `min(limit*2, 10)` 候选）|LightRAG 查询黑神话/2077 继续混入《只狼》等无关游戏片段及关联图谱节点（Judge 2.33/5）|在 `knowledge/usecase` 做信封头+`SourceKey` 过滤，零改 LightRAG 存储或 API|-|
|I4|USER|U1 U2 R4|在 `catalog.Service.SearchDetailed` 增加默认关闭的可选 `MatchSummary` 简介/类型同义词召回；在 `TriageNode` 补齐 `T3` `SourceCatalog` 与轮次预算/平台 `ConstraintOverrides` 提取；在 `UnifiedAssistant` T3 推荐补召站内目录（`<=100` runes 有界超时、`evidenceStore.Add`）并执行 `EvaluateCatalogCandidates` 硬约束过滤|T3 推荐继续跳过站内目录或因缺少轮次预算/平台约束导致超预算游戏误判 `Eligible`|通过可选 `MatchSummary` 隔离 T3 与 T1，零破坏 T1 精确消歧|-|
|I5|USER|U1 U2 R5|在 `UnifiedAssistant` T4 合成前按 URL 去重并做权威度 Top-K 证据裁剪（总计 `<=20` 条，含最多 14 条网页证据）；在 `admineval/usecase/service.go` 透传完整 `judgeOutput` 至 `EinoJudgeRunner` 并提升窗口至 `5000` runes 附显式截断提示|T4 合成继续塞入 32–46 条冗余证据，且 4000+ 字完整长回答在 `service.go` 被截断导致 Judge 误判中途中断|复用既有 `RankAndCapWebEvidenceWithFreshness` 并仅调整 Judge 传参，零改 ReAct 与 DB 截断上限|-|
|I6|USER|U1 U2 R6|在 `PreferenceExtractorNode` 增补标准词典提示、确定性中英同义词归一化、去重与每数组 `<=6` 上限；在 `EinoJudgeRunner` 注入当前日期与按 `CaseType` 定制裁判提示词；校准 `golden-web-01`（Steam 官方页）与 `golden-web-03`（`heishenhua.com` 纯 SPA 空壳）并提供独立 `--sync-golden` 选项（保留 `baseline-v1` 历史）|偏好中文标签与下游英文词典失配、Judge 将当前年份真实补丁误判为未来幻觉及误评偏好空输出、未验证 Cloudflare Wiki 探针引入线上波动|仅改 Prompt/归一化/裁判封装与 2 条黄金探针，零改 DB Schema 与 HTTP 契约|-|

## 验收

|AC|范围|结果|
|---|---|---|
|AC1|I1|`TriageNode`（`<tier_rules>` 含具体游戏名写操作豁免 + `normalizeTriageDecision`）与 `prompts/main-agent-direct.md` 将写操作请求（领券/下单/付款/发帖）规范化为 `T0_DIRECT` / `readonly_action` / `readonly_refusal`（`units=[]`），回答清晰说明只读边界并引导自助操作，且 `off_topic_refusal` 与 `guardrail_refusal` 单测与 70 题离线回归全绿|
|AC2|I2|`TriageNode` 提示词及归一化对评价/口碑类问题（原句/`ResolvedQuery`/`u.Text`）自动包含 `forum`；`ForumAdapter.SearchForum` 对空查询返回空、对无命中中文长问句执行最多 3 次有界回退搜索（`<=100` runes、停用词不发回退、超时保留已有命中）并按 `post.ID` 去重返回最多 `limit` 条|
|AC3|I3|`knowledge.Service.Search` 在 `in.GameCode != ""` 时扩取至多 `min(in.Limit*2, 10)` 候选，并经 `Game-Code:` 头 + `SourceKey` 二阶段过滤剔除所有来自冲突游戏的 chunk、续片与 entity/relationship，优先返回匹配游戏证据并保留无冲突图谱补充；`in.GameCode == ""` 时保持原行为零回归|
|AC4|I4|`catalog.Service.SearchDetailed` 默认 `MatchSummary=false` 时与既有 T1 精确消歧完全一致；`MatchSummary=true` 时能按简介/平台/中英类型同义词召回带完整价格与平台的目录游戏（无类型词的泛推荐才兜底）；`TriageNode` 为 `T3_PLANNING`（`recommend_games`）强制包含 `SourceCatalog` 并提取轮次预算/平台 `ConstraintOverrides`；`UnifiedAssistant` T3 推荐补召站内目录（`<=100` runes、`CatalogTimeout`、注册 `evidenceStore`）并经 `EvaluateCatalogCandidates` 正确将超预算/不符平台游戏判为 `Rejected`、符合条件游戏判为 `Eligible`|
|AC5|I5|`UnifiedAssistant` T4 深度搜索合成前依据 `input.Message` 推导 `preferRecent`、按规范 URL 去重并裁剪至总计 `<= 20` 条（站内证据 `<= 6` 条 + 高权威网页证据 `<= 14` 条、单域名 `<= 3` 条）；`admineval.Service` 向 `s.judge.Judge` 透传未截断 `judgeOutput`（保持 `OutputPreview <= 4000`），`EinoJudgeRunner` 支持最多 `5000` runes 并在 `> 5000` 时附加显式截断说明|
|AC6|I6|`PreferenceExtractorNode` 输出经确定性同义词表归一化（如 `恐怖->horror`、`大型RPG->rpg`、`肉鸽->roguelike`、`魂类->soulslike`、`双人合作->co-op`、`Switch->switch`、`PS5->ps5`、`PC->pc`）、保留未知合法标签小写、去重且每数组 `<= 6` 项；`EinoJudgeRunner` 注入当前日期（含 `WithClock`）且按 4 类 `CaseType` 区分裁判提示词；`golden-web-01` 指向 `https://store.steampowered.com/app/2358720/Black_Myth_Wukong/`、`golden-web-03` 指向 `https://www.heishenhua.com/`（纯 SPA `empty_shell`），`eval-live` 默认 `--seed` 不覆盖自定义用例，显式 `--sync-golden` 可独立运行并仅更新 `golden-*` 且保留全部历史批次|
|AC7|I1 I2 I3 I4 I5 I6|全量 `make eval`（70/70）、Go `-race`、`make architecture`、`make pr-check BASE_REF=origin/master`、`make spec-check` 全部通过；合入部署至杭州 ECS 后，执行 `--sync-golden` 与 `baseline-v2` 复跑（完整保留 `baseline-v1` `runId=1..7`），对比 `baseline-v1` vs `baseline-v2` 验证通过率与 Judge 得分显著提升且 `xiaolanhe` 保持 `restarts=0`、`oom=false`、内存 `< 192MiB`|

|S|验收|前提|操作|预期|
|---|---|---|---|---|
|S1|AC1|假模型分别返回带游戏名写操作（`readonly_action`）、`off_topic` 与 Prompt 注入输入；加载 `prompts/main-agent-direct.md`|运行 `TriageNode`、`UnifiedAssistant` 单测及提示词校验|带游戏名写操作规范为 `T0_DIRECT` + `readonly_refusal` 且 `units=[]`；`off_topic` 保持 `off_topic_refusal`；Prompt 注入保持 `guardrail_refusal`；`prompts/main-agent-direct.md` 含三类拒答规则|
|S2|AC2|社区服务含《黑神话：悟空》评测帖；分别测试整句中文口碑查询、空查询、纯停用词查询与第 2 次查询超时|调用 `ForumAdapter.SearchForum` 与 `TriageNode` 口碑路由单测|Triage 口碑查询自动含 `forum`；整句查询触发有界拆词回退（`<=3` 次）命中并按 `post.ID` 去重；空/纯停用词不发无效回退；后续超时保留已有命中|
|S3|AC3|LightRAG 桩返回 `black-myth-wukong` chunk、同文档 `relationship`、`sekiro` 串台 chunk 及同 `SourceKey` 的 `sekiro` 无头 `entity`/`relationship`|调用 `knowledge.Service.Search`（`GameCode="black-myth-wukong"` 与 `GameCode=""`）|provider 扩取至 `10`；指定 `GameCode` 时仅返回 `black-myth-wukong` 匹配项与无冲突关系，0 条 `sekiro` chunk 或同 `SourceKey` 实体/关系；`GameCode=""` 原样返回|
|S4|AC4|目录含《哈迪斯》（78 元 PC 肉鸽）、《黑神话：悟空》（268 元 PC 动作）等；用户提问「我只有 PC，预算 100 元以内，推荐耐玩肉鸽」；Triage 仅输出 `web`|分别测试 `SearchDetailed`（`MatchSummary=false` vs `true` + 泛问兜底）、`TriageNode` T3 约束/源归一化与 `UnifiedAssistant` T3 推荐（含 `>100` runes 截断）|`MatchSummary=false` 保持 `DisambiguationNone` 0 项；`MatchSummary=true` 命中《哈迪斯》；Triage 自动含 `SourceCatalog` 并提取 `MaxPriceMinor=10000, Currency="CNY", Platforms=["pc"]`；`UnifiedAssistant` 生成 `request.Plan` 中《哈迪斯》在 `Eligible`、《黑神话：悟空》在 `Rejected`（`max_price`）|
|S5|AC5|T4 `deepSearch` 桩返回 4 条 `lightrag` + 2 条 `catalog` + 28 条含重复 URL 的 `web` 证据（共 34 条）；`admineval.Service` 端到端传入 4500/6000 runes 回答至 `EinoJudgeRunner`|运行 `UnifiedAssistant.GenerateDiagnostic(..., DeepSearch:true)`、`admineval.Service.RunLive`（`EnableJudge:true`）与 `EinoJudgeRunner.Judge`|送入合成节点证据被去重裁剪至 `<=20` 条（6 条站内 + 14 条高权威去重网页，单域名 `<=3`）；`admineval.Service` 透传完整 `judgeOutput`（`OutputPreview<=4000`），Judge 对 `4500` runes 不截断、对 `6000` runes 截断至 `5000` 并附显式截断说明|
|S6|AC6|偏好桩返回 `["大型RPG", "魂类游戏", "恐怖", ...]`（含超 6 项与未知合法标签）及空增量；Judge 桩检查系统与用户提示；`eval-live` 测试 `--seed` 与独立 `--sync-golden`|运行 `PreferenceExtractorNode`、`EinoJudgeRunner`、`golden` 与 `eval-live` 单测|偏好归一化为小写规范标签、保留未知合法标签小写、去重且每数组 `<=6` 项；空对话返回全空增量；Judge 提示含固定时钟日期且 4 类 `CaseType` 使用不同 rubric；`--seed` 不改既有项、独立 `--sync-golden` 仅更新 `golden-*` 且不删历史|
|S7|AC7|PR 合并并部署至杭州 ECS，`baseline-v1` (`runId=1..7`) 完整留存|执行 `docker exec deploy-xiaolanhe-1 ./eval-live --sync-golden --run-offline --run-live --enable-judge --label baseline-v2 --json` 并核查 ECS 指标与历史留存|`baseline-v1` 历史批次零丢失；`baseline-v2` 全部批次完成，各项 P0/P1 目标较 `baseline-v1` 实测改善，`xiaolanhe` `restarts=0`、`oom=false`、`< 192MiB`|

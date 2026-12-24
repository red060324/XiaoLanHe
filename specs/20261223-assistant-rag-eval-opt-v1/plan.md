# 架构与实施计划

## 总体设计

本方案针对 `baseline-v1`（`runId=1..7`）暴露的 6 项 P0+P1 真实生产缺陷，在现有模块边界内精准落地，保持零 PostgreSQL Schema 迁移、零 HTTP 契约改动、零新增容器与完整保留 `baseline-v1` 历史批次：

1. **P0-1 只读能力边界拒答（`AC1`）**：
   - `internal/assistant/agent/eino/triage_node.go`：
     - 在 `triageInstruction` `<tier_rules>` T0_DIRECT 增加第 4 条：**站内写操作越界请求**（代领优惠券、下单/付款、发帖/改帖/删评论、修改账号资料等）→ 设为 `tier="T0_DIRECT", intent="readonly_action", skillId="generic_qa", responseMode="readonly_refusal", units=[]`（明确说明仍属游戏/平台场景，不要误判为 `off_topic_refusal`）；同时修订 line 32 规则，显式豁免写操作请求（「凡提到任何具体游戏作品的只读查询一律进入 T1/T2/T3；但代领优惠券/下单/发帖等写操作即使提及具体游戏也必须走 T0_DIRECT/readonly_refusal」）。
     - 在 `<output_contract>` 的 `intent` 与 `responseMode` 枚举中分别加入 `"readonly_action"` 与 `"readonly_refusal"`。
     - 在 `normalizeTriageDecision` 中补充：`strings.EqualFold(d.Intent, "readonly_action") || strings.EqualFold(d.ResponseMode, "readonly_refusal")` 时统一归一化为 `Tier=TierDirect, Intent="readonly_action", SkillID="generic_qa", ResponseMode="readonly_refusal", Units=nil`。
   - `prompts/main-agent-direct.md`：在 `<domain_scope>` 新增第 3 条：当【输出模式】为 `readonly_refusal` 或用户要求代领优惠券、下单支付、发帖修改社区内容时，用 1~2 句友好中文说明小蓝盒助手是只读问答助手，无法代为执行领券、下单付款或内容修改操作，并自然引导用户前往站内「优惠券/商品库/社区」页面自助完成。

2. **P0-2 `SourceForum` 社区帖子召回打通（`AC2`）**：
   - `internal/assistant/agent/eino/triage_node.go`：在 `<tier_rules>` T2_RESEARCH 补充：涉及「玩家评价/真实口碑/值不值得买/优缺点/社区讨论」时，`sources` **必须**包含 `"forum"`（可并行 `"lightrag"`/`"web"`）；在 `normalizeTriageDecision` 中综合检查用户原始 `message`、`d.ResolvedQuery` 与 `u.Text` 是否命中口碑关键词（`评价`/`口碑`/`值不值得买`/`优缺点`/`社区`/`评测`/`玩家反馈`），若命中且 `allowedSources[SourceForum]` 开启，确定性向首个 T2 单元补入 `entity.SourceForum`。
   - `internal/assistant/agent/eino/retrievers.go`（`ForumAdapter.SearchForum`）：
     - 若 `strings.TrimSpace(query) == ""` 直接返回 `nil, nil`（避免空串命中全站帖子）；
     - 清洗并截断原查询至 `<= 100` runes 执行第 1 次 `ListPosts`；若命中数 `< limit`，调用 `extractForumSearchTerms(query)` 提取最多 2 个补充关键词（优先提取 `《...》` 内实体名及按空格/标点切分后剔除停用词的最长词 `>= 2` runes，全部截断 `<= 100` runes 且与原查询去重；纯停用词返回空切片不发回退），总调用次数硬上限 `<= 3` 次；
     - 每次回退前检查 `ctx.Err() != nil`；若前序调用已收集 `len(items) > 0` 而后续回退遇 `ForumTimeout`（`600ms`）超时或出错，直接返回已有部分命中 `items, nil`；按 `post.ID` 去重汇总最多 `limit` 条证据，单篇正文截断至 `1200` runes。

3. **P0-3 LightRAG 跨游戏串台过滤（`AC3`）**：
   - `internal/knowledge/usecase/service.go`（`Service.Search`）：
     - 当 `in.GameCode != ""` 时，构造 `providerIn := in` 并将 `providerIn.Limit = min(in.Limit*2, 10)`（扩取候选池）；
     - 新增纯函数 `filterEvidenceByGameCode(items []entity.Evidence, wantGameCode string, limit int) []entity.Evidence` 采用**二阶段 `SourceKey` 联动过滤**：
       - Pass 1：扫描每条 `ev.Text` 前 12 行的 `Game-Code:` 信封头，按 `ev.SourceKey` 登记 `matchedSources`（头匹配 `wantGameCode`）与 `conflictSources`（头非空且不匹配 `wantGameCode`）；
       - Pass 2：丢弃自身头冲突 **或** `ev.SourceKey` 位于 `conflictSources` 的全部 chunk、续片及 entity/relationship；将剩余条目分两桶——桶 1（自身头匹配或 `SourceKey` 位于 `matchedSources`）优先，桶 2（无冲突未知来源图谱补充）居后，合并截断至 `in.Limit`。
     - 当 `in.GameCode == ""` 时保持原行为零变更。

4. **P0-4 T3 推荐硬约束强制命中站内目录与轮次约束解析（`AC4`）**：
   - `internal/catalog/usecase/service.go`：
     - `DetailedSearchInput` 增补可选字段 `MatchSummary bool`（默认 `false`，保证 T1 精确消歧与所有既有调用零行为变化）。
     - 在 `SearchDetailed` 中，仅当 `in.MatchSummary && len(slugs) == 0 && query != ""` 时调用 `matchCatalogBySummary(query, catalogPool, limit)`：提取查询中的中文/英文词与标准类型/平台同义词（`肉鸽`/`roguelike`/`roguelite`、`动作`/`action`、`rpg`/`角色扮演`、`魂类`/`soulslike`、`策略`/`strategy`、`生存`/`survival`、`联机`/`合作`/`co-op`、`开放世界`/`open world`、`pc`/`switch`/`ps5` 等），按 `Name + Summary + Aliases + Platforms` 命中度打分排序并加载最多 `limit` 款完整游戏详情；仅当查询不含任何具体类型词（泛推荐如「推荐便宜游戏」）时才兜底返回目录前 `limit` 款游戏。
   - `internal/assistant/agent/eino/triage_node.go`：
     - `<tier_rules>` T3_PLANNING 与 `<output_contract>` 增补可选 `constraintOverrides`（`hard.maxPriceMinor`, `hard.currency`, `hard.platforms`, `softGenres`）并强调推荐游戏须包含 `"catalog"`；
     - `normalizeTriageDecision` 对 `Tier == TierPlanning && SkillID == "recommend_games"`：① 若 `allowedSources[SourceCatalog]` 开启则确保首个 unit 包含 `entity.SourceCatalog`；② 确定性补解析用户原句中显式预算（如 `100元以内`/`预算100`/`100块以下` → `MaxPriceMinor=10000, Currency="CNY"`）与显式平台（`PC`/`Switch`/`PS5`/`Xbox`）填充缺失的 `d.ConstraintOverrides.Hard`。
   - `internal/assistant/usecase/unified.go`：在 T3 `recommend_games` 分支（执行 `EvaluateCatalogCandidates` 之前），若 `len(outcome.CatalogGames) == 0 && a.catalog != nil`，构造截断至 `<= 100` runes 的 `fallbackQuery`，在有界超时（`500ms`）内调用 `a.catalog.SearchDetailed(..., Query: fallbackQuery, Limit: 10, MatchSummary: true)`（失败仅记日志 best-effort 不阻断已有网页推荐），初始化 `outcome.EvidenceBySlug`（若为 nil），经 `evidenceStore.Add(...)` 注册每款游戏并同步写入 `outcome.CatalogGames`、`outcome.EvidenceBySlug` 与 `request.Evidence`，再执行 `EvaluateCatalogCandidates`。

5. **P1-5 T4 深度搜索证据裁剪与 Judge 5000-rune 端到端防误判（`AC5`）**：
   - `internal/assistant/usecase/unified.go`：在 T4 `deepSearch` 拿到 `dsOutcome.Evidence` 后，新增 `capDeepSearchEvidence(items []entity.Evidence, preferRecent bool, now time.Time) []entity.Evidence`：
     - 依据 `input.Message` 时效关键词推导 `preferRecent`（与 `fallbackTriage` 一致），传入 `a.currentTime()`；
     - 先按规范化 URL 对网页证据精确去重，再复用 `RankAndCapWebEvidenceWithFreshness(deduped, 14, 3, preferRecent, now)` 裁剪网页证据至最多 14 条（单域名最多 3 条）；非网页站内证据（优先 `catalog`、`forum`，再 `lightrag`）最多保留 6 条，总证据硬上限 `<= 20` 条，保留既有 `ev.ID` 与引用重编号兼容。
   - `internal/admineval/usecase/service.go`（`executeLiveCase`）：向 `s.judge.Judge(...)` 透传未截断的 `judgeOutput`（`item.OutputPreview` 仍维持 `MaxOutputPreviewRunes=4000` 入库上限）。
   - `internal/admineval/repository/runtime/runners.go`：`EinoJudgeRunner.Judge` 统一将 `in.Output` 截断上限提升至 `5000` runes，且当 `utf8.RuneCountInString(in.Output) > 5000` 时在末尾显式拼接 `\n[注：评测预览已截断，请勿因尾部截断扣减完整性分]`。

6. **P1-6 L3 偏好中英规范化 + 裁判时间/类型感知 + 黄金探针校准（`AC6`、`AC7`）**：
   - `internal/assistant/agent/eino/preference_extractor.go`：
     - 在 `preferenceExtractInstruction` 明确引导输出规范小写英文标签（`pc`/`switch`/`ps5`/`xbox`/`steam_deck`、`roguelike`/`rpg`/`action`/`soulslike`/`co-op`/`horror`/`strategy`/`fps`/`simulation`/`indie` 等）；
     - 新增确定性后处理 `normalizePreferenceDelta(d entity.PreferenceDelta) entity.PreferenceDelta`：将常见中文/混写标签映射至标准词典（保留未知合法标签的小写形态）、去重并裁剪每数组 `<= 6` 项；同步更新既有 `preference_extractor_test.go` 断言。
   - `internal/admineval/repository/runtime/runners.go`：
     - `EinoJudgeRunner` 增补 `now func() time.Time` 与 `WithClock(fn func() time.Time) *EinoJudgeRunner`；
     - 用户消息注入 `【当前日期】YYYY-MM-DD`，并在系统提示明确「严禁基于旧训练截止日期将当前年份及之前的版本/赛季/发售信息误判为未来幻觉」；
     - 按 `in.CaseType` 选择专用裁判系统提示：`assistant_e2e`、`kb_recall`、`web_extract`、`preference_extract`（明确说明空对话输出全空数组即最佳零幻觉表现，不得当问答回复评判）。
   - `internal/admineval/golden/cases.go` 与 `cmd/eval-live/main.go`：
     - `golden-web-01` 更新为 `source_authority.go` 一级官方站 `https://store.steampowered.com/app/2358720/Black_Myth_Wukong/`（`MinChars: 120`，关键词 `["Black Myth", "Wukong"]`）；`golden-web-03` 更新为 `https://www.heishenhua.com/`（标题更新为「纯 SPA 空壳识别探针：黑神话悟空官网」，`ExpectedErrorClass: "empty_shell"`）；
     - `cmd/eval-live/main.go` 在 `evalServiceAPI` 增补 `UpdateCase(ctx, id, item)`，放宽参数校验支持独立运行 `--sync-golden`（仅更新已存在 `golden-*` 用例并补齐缺失项，不删除任何 `eval_run`/`eval_run_item` 历史；`--seed` 保持非破坏性原行为）。

## 风险与回退

- **回归防护**：T1 精确消歧保持 `MatchSummary=false`；70 题离线确定性回放（`make eval`）与全量 `-race` 单测作为合并前硬门禁；`baseline-v1`（`runId=1..7`）历史批次完全只读留存。
- **架构与安全**：全变更严格留在既有模块内，零新依赖、零 DB 迁移、零 HTTP 契约修改、助手继续保持严格只读与 `UserID=0`/`SessionKey=""` 诊断隔离。
- **回退措施**：如 `baseline-v2` 某维度出现退化，可通过 `/admin/eval` 历史对比接口直接定位单题退化原因，或直接回滚前序镜像版本零损恢复。

# Graphiti 检索候选与多引用来源回填修复及 45 款试点扩容

- Format: 2
- Status: READY
- Mode: FULL
- Risk: high
- Branch: fix/graphiti-retrieval-and-source-backfill
- Base: 1f6f8232b0151920f45f4364cdf566b092b65c8e
- Owner: XiaoLanHe

## 背景与限制

承接本地归档分支 `docs/knowledge-45-game-rollout`（提交 `488c793`）的 20 款线上审计与 45 款隔离验证结论，按用户确认（U4、U5）分阶段推进：先修复已定位的侧车候选截断、主图槽位无来源实体挤压与多引用来源回填三项代码缺陷并走完整规格评审与 PR 验证；因本次改动涉及 `internal/`，PR 获用户批准合入 `master` 后即由 `.github/workflows/deploy-ecs.yml` 自动构建部署 `xiaolanhe`（向后兼容旧侧车），随后在人工门控下显式同步重建 ECS `graphiti` 侧车并执行 20 款百炼生产回归准入；准入全部通过且用户单独明确确认 `160 MiB` 停批监测口径与首篇试点选型后，在保留 LightRAG 回退、维持 FalkorDB `200 MiB` 容器限额且不改《矿井》存量图数据的前提下，完成无在途写入窗口盘空间核查、不停服知识库留底备份与 45 款逐批试点扩容。

历史规格 `20261225-graphiti-falkordb-knowledge`、`20261226-graphiti-sidecar-and-20game-expansion` 与 `20261227-knowledge-45-game-rollout` 分别记录引擎切换、20 款扩量及只读/隔离评估，本规格是当前分支唯一活动规格。

## 最小范围

|I|类型|来源|行为|删除后果|更小替代|确认|
|---|---|---|---|---|---|---|
|I1|USER|U4 R9|修复侧车 PG 候选截断（针对 `helldivers-2` PG 第 11 章被反复轮询挤出前 16）：将 `_round_robin_by_source` 替换为每 `source_key` 保底 1 条、按原序补满 16 条并按原始下标升序输出，保持既有单批精排上限 `<= 36`（R9）|`helldivers-2` 等单篇多相关章继续被截出精排，20 款检索缺口无法消除|扩池至 20 章（总池 40）会破坏 R9 既有 `<= 36` 单测约束并增加精排开销|-|
|I2|USER|U4|修复主图槽位无来源实体挤压（针对 `slay-the-spire` 前五全为正文零图信号）：在 `_select_balanced_results` 中以相对图最高分比例门槛优先选取带来源引用的图事实进入主图槽位，并取消纯按分覆盖重排使带来源图事实排在回落无键实体之前，无合格带来源图事实时回落原按分选择|高分无键实体继续占满主图槽位并在 Go 来源过滤后被压出前五，导致前五零图信号|修改共享 Go `filterEvidenceByGameCode` 放行无键实体既无法提供文档引用，又会波及 LightRAG 跨游戏隔离|-|
|I3|USER|U4|修复多引用来源回填：侧车保留 `episode_uuid` 兼容字段同时回传完整 `episode_uuids`；Go 客户端在单次批量 `ResolveEpisodeSources` 中查询全部去重候选 UUID，按序采用首个命中 PG 的登记来源回填 `SourceKey`、`ReferenceID` 与 `patch_version`，全部未命中时保持 `SourceKey` 为空不伪造|首引用指向旧节点但其余引用已登记的关系（如《矿井》13 条多引用边）持续丢失可追溯来源|人工修订线上《矿井》图数据违反 U5“保持存量原状不动”的约束|-|
|I4|USER|U1 U4 U5 R3|保留既有安全、完整性与回退底线：保留既有跨游戏隔离边界（不修改共享 `filterEvidenceByGameCode` 拦截逻辑）、保留线上 20 款（68 篇、455 章）数据完整性与既有已达标用例不回退、保留 LightRAG 回退资产与默认服务定义、保持《矿井》存量旧节点及 65 条关系原状不动、不调高 FalkorDB `200 MiB` 容器限额|破坏跨游戏隔离或 20 款基线、丧失 8 款 LightRAG 应急回退或违反用户明确划定的存量与内存边界|无更小替代，属用户硬性约束与既有安全边界|-|
|I5|USER|U4 U5|合入并获批上线后分两步推进：第一步用百炼生产模型完成 20 款回归核查，以 `I1`/`I2`/`I3` 三项修复通过作为扩容硬准入闸门（未通过则停止扩容并排查或回退），`golden-kb-09` 与 `vampire-survivors` 仅作非阻断观察记录；第二步在准入通过且确认停批监测口径后，先以单篇（1 款）试点起步再逐批扩容至 45 款，触达 `160 MiB` 预警停批线或出现重启、OOM、对账异常即冻结后续批次、不强行扩满 45 款|修复合入后无法在真实百炼模型与 2G ECS 上验证并安全扩充游戏覆盖，或带未验证缺陷与内存风险进入扩容|先止步单篇试点再按实测决定后续批次，本项本身已采用最小渐进试点|-|
|I6|REQUIRED|I1 I2 I3 I4 I5 R2 R3 R4 R5 R6 R7 R8 R9 R11|维持既有 HTTP/SSE 与侧车向后兼容契约，合入前补齐覆盖非预分散多文档保底、RRF 降级保序、`limit=3/4` 防重排挤压、无合格带来源关系回落实体及多引用首空/首旧/全未登记反例的离线测试与竞态测试；上线阶段在 `xiaolanhe` 部署后显式同步重建 ECS `graphiti` 侧车容器并核验版本生效，扩容前须在无在途写入窗口完成只读盘空间核查与不停服知识库留底备份|无法在合入前证明三项修复在边界与降级场景无回归，自动部署漏更侧车会导致线上修复不生效，无留底备份则单篇试点异常时无法同版回退|仅跑已有 6 项侧车测试无法覆盖新引入的排序、门槛与多引用反例；不显式同步侧车则 R11 自动部署只更新 Go 容器|-|
|I7|UNKNOWN|U4 U5 R1 R8|`160 MiB` 预警停批的具体监测指标（容器 cgroup 当前值、单调不减历史峰值或 FalkorDB 内部内存）与采样时机及其与线上既有 `156.63 MiB` cgroup 峰值的衔接方式；`slay-the-spire` 实体与关系的生产精排分比、`golden-kb-09` 零图信号精确成因、`vampire-survivors` 在生产 `qwen3-rerank` 下的排序、FalkorDB `signal 11` 触发根因，以及百炼模型在 `160 MiB` 停批线下实际可容纳的新增篇数|不将未确认的监测口径、未知分比或未复现崩溃当成既定承诺；具体监测建议与首篇选型随方案交用户确认后再启动线上导入|保持未知并按观测记录，触线或阻断即停批交用户决策|-|

## 验收

|AC|范围|结果|
|---|---|---|
|AC1|I1 I6|侧车 PG 候选筛选以“每 `source_key` 保底 1 条 + 按原序补满 16 条 + 按原始下标升序输出”替换持续轮询：对 PG 预分散 20 章候选（单游戏 `<= 8` 篇），第 11 位目标章保持原序留存在 16 章候选内进入精排并排入可见前五；对非预分散多文档候选保证各文档至少 1 条入选且维持原始下标顺序；在 RRF 降级路径保持原始输入下标顺序；单批精排候选总数保持 `<= 36`。|
|AC2|I2 I6|侧车 `_select_balanced_results`（含正文与图共存主分支及 0 正文纯图早退分支）统一通过相对最高图分比例门槛优先选取带来源引用的图事实并前置保序（取消第 159 行纯按分覆盖重排），使高分无键实体在公开 `limit=3/4/5` 经 Go 来源过滤后不再把合格带来源关系挤出可见窗口；无合格带来源图事实时回落原按分选择，不引入低分噪声关系，且相对门槛在 RRF 降级下同样将合格带来源关系置于主图首槽位。|
|AC3|I3 I6|侧车在保留 `episode_uuid` 兼容字段的同时返回完整 `episode_uuids`；Go `graphiti.Client.Search` 单次批量去重调用 `ResolveEpisodeSources`，按序选用首个命中 PG 且非空 `SourceKey` 的登记来源回填 `SourceKey`、`ReferenceID` 与 `patch_version`；旧侧车仅传单字段时向后兼容；`ResolveEpisodeSources` 遇 `ctx` 取消或超时立即向上传播错误不吞错，非取消 DB 错误或全部候选均未在 PG 登记时保持 `SourceKey=""` 不伪造来源。|
|AC4|I4 I6|共享 `filterEvidenceByGameCode` 跨游戏拦截逻辑、LightRAG 默认服务与回退资产、FalkorDB `200 MiB` 限额及《矿井》存量图数据保持原状不变；本变更直接相关的离线测试套件（`deploy/graphiti/tests`、`./internal/knowledge/...`、非 DB `admineval`、`workflow-test`、前端 Vitest）正执行且零失败零跳过，全仓 `make pr-check BASE_REF=origin/master` 通过并如实列明既有外部中间件 opt-in 跳过项。|
|AC5|I5 I6|PR 获批准合入并经自动部署更新 `xiaolanhe` 后，显式同步重建 ECS `graphiti` 侧车并核验版本与基线零破坏；在杭州 2G ECS 用百炼生产模型完成全部 20 款既有游戏回归准入（除单列非阻断观察的 `vampire-survivors` 外其余 19 款全过双通道、《矿井》多引用非首项回填与 52 条旧边不伪造实证、18 题 `kb_recall` 18/18 零退化、`golden-kb-09` 单列观察）；20 款准入全过且用户单独确认 `160 MiB` 停批监测口径与首篇选型后，完成无在途写入窗口盘空间检查、不停服留底备份与单篇试点逐批扩容，触达健康容量停批线即受控止步（不标失败），遇任何故障或质量不通过即冻结止损并保留 LightRAG 回退与《矿井》原状。|

|S|验收|前提|操作|预期|
|---|---|---|---|---|
|S1|AC1|PG 预分散 20 章候选（单游戏 `<= 8` 篇，目标章位于第 11 位，类似 `helldivers-2`）|调用侧车检索候选筛选与精排|目标章保持原第 11 位顺序留存在 16 章候选内送入精排并排入可见前五；单批精排候选总数 `<= 36`。|
|S2|AC1|非预分散 20 章候选（`doc-a` 18 条 + `doc-b` 1 条 + `doc-c` 1 条，分别位于第 19、20 位）或精排失败回落 RRF（高分 `A1, A2` 位于低分 `B1, C1` 之前）|调用侧车检索候选筛选与 RRF 回退|非预分散场景 `doc-b`/`doc-c` 均获保底入选前 16 且按原始下标排在尾部不破坏 `doc-a` 序；RRF 回退保持原输入下标顺序，高分 `A2` 不被压到低分 `B1`/`C1` 之后。|
|S3|AC2|无键实体精排分数高于带来源关系（含主分支 `limit=5` 及 `limit=3/4` 放大后 `limit=6/8/10` 下恰好 1 条合格关系加高分实体混排，以及 `chunks=[]` 0 正文纯图分支）|经侧车 `_select_balanced_results` 及 Go `filterEvidenceByGameCode`（含助手 `SearchAdapter.SearchEvidence`）|合格带来源关系稳居主图首槽位（第 2 位；纯图分支前置），不被第 159 行重排回退，经来源回填后在 `limit=3/4/5` 保留于可见窗口，不再零图信号。|
|S4|AC2|所有带来源关系分数低于 `0.35 * graph_top`、纯实体无关系、空引用关系，以及精排失败降级 RRF（得分 `0.010–0.016` 且 `"ent:" < "rel:"`）|调用侧车 `_select_balanced_results` 与 `GraphitiService.search`|低分/空引用关系不挤掉高分实体（回落按分选取）；纯实体正常回落；RRF 降级下 `items[1]` 仍为合格带来源关系而非无键实体。|
|S5|AC3|FalkorDB 边携带多条 `episodes` 引用或零条引用|调用侧车 `GraphitiService.search`|响应同时含 `episode_uuid`（首项或空）与 `episode_uuids`（完整列表或空列表），不破坏既有消费方。|
|S6|AC3|Go 客户端收到双已登记有序多引用边（`["ep-old", "ep-reg-1", "ep-reg-2"]`）、首空次已登记边、旧格式单字段边、全未登记旧 UUID 边（《矿井》52 条形态），以及 `ResolveEpisodeSources` 非取消报错或 `ctx` 取消场景|经 `graphiti.Client.Search`、`Service.Search` 与助手 `SearchAdapter.SearchEvidence`|单次批量去重查 PG（不含已有 `SourceKey` 项）；双已登记边确定性选中 `ep-reg-1` 并更新 `SourceKey`/`ReferenceID`/`patch_version` 进入 `matched` 与助手 `Title`；旧单字段兼容；全未登记或非取消 DB 错保持 `SourceKey=""` 且 `ReferenceID` 保留原值不伪造；`ctx` 取消在侧车与 PG 解析两处均返回 `context.Canceled`。|
|S7|AC4|完成侧车与 Go 修复代码及单测改动|核对 `make spec-diff` / `git status --short` 并运行直接相关离线套件与全仓门禁|`service.go`、Compose `200m` 与 LightRAG 资产无未授权修改或未跟踪文件；直接相关离线套件正执行且 0 失败 0 跳过；全仓 `make pr-check` 通过并如实列明既有外部中间件 opt-in 跳过项。|
|S8|AC5|合入前已记录原 `xiaolanhe` ACR `RepoDigest` 与本地备份 `graphiti` 镜像标签；PR 合入触发 `xiaolanhe` 自动部署后，核验缓存一致并显式同步重建 ECS `graphiti` 侧车|核验 `xiaolanhe` 镜像摘要、侧车内 `engine.py` SHA-256、`/healthz` `/readyz` `/health` 及 20 款/回退资产基线|运行版本与合入提交一致，三处健康检查 HTTP 200，FalkorDB 维持 `200m` 无重启，20 款 68 篇 455 章、《矿井》与 LightRAG 零变更。|
|S9|AC5|侧车生效后在 ECS 用百炼生产模型执行全部 20 款回归准入|复测 `checks-45.json` 全部 20 款原库主测（19 款必过 + `vampire-survivors` 观察）、《矿井》直调侧车+公开路由多引用非首项回填实证与 18 题 `kb_recall`（`golden-kb-09` 单列观察）|19 款双通道全过且 0 PG/RRF 降级 0 跨游戏泄露，《矿井》多引用边 `referenceId` 切至已登记次项且 52 条旧边不伪造、65 条存量未变，18 题 18/18 零退化；任一必过项失败即阻断扩容并排查或回退。|
|S10|AC5|20 款准入通过且用户单独明确确认 `160 MiB` 停批监测口径（cgroup v1 + `used_memory`）与首篇选型|在无在途写入窗口核查磁盘与持久化健康并留底 PG+`appendonlydir`（不手工触发 `BGSAVE`），再单篇试点并逐批扩容，遇失败/超时禁盲目重跑 CLI、语义或检索不合格用受控删除止损|备份前后摘要一致；触达已确认 `160 MiB` 容量停批线即受控止步（健康停批不标失败）；遇重启、OOM、对账差、跨游戏泄露、导入失败或质量不通过即冻结止损，全程保留 LightRAG 回退与《矿井》原状。|

# 验证计划

|V|阶段|场景|环境|操作|断言|
|---|---|---|---|---|---|
|V1|PRE_MERGE|S1|Go 单元测试|go test -count=1 -v ./internal/knowledge/repository/lightrag -run '^TestSearchUsesFixedCapsAndDropsUnmanagedEvidence$'|改前断言失败，改后请求含 6000/8000/30000 与 include_references=true 且其余参数不变|
|V2|PRE_MERGE|S3|Go 单元测试|go test -count=1 -v ./internal/knowledge/entity -run '^TestPlanGraphAliasMerges$'|S3 全部边界（空别名 `(...)`/`（）`/`( )`、`+` 与 `/`、非截断前缀、截断 `...`/`…`、全员截断选目标、`ss/us/is`/短词、全角括号、空主名、无/混杂/跨游戏来源、小蓝盒空别名/大小写/目标组归并/匹配待复核组、单别名风险标记、乱序摘要一致）各有独立用例且 PASS（用例数 > 0）|
|V3|PRE_MERGE|S4|Go 单元测试|go test -count=1 -v ./internal/knowledge/entity -run '^TestGraphAliasOverrides$' 与 ./cmd/normalize-knowledge-graph -run '^TestEmbeddedOverrides$'|独立于 JSON 文件硬编码 R6 17 组 39 实体样例断言 len==17、InvalidOverrides==0、ReviewGroups==0、精确 8 组合并/部分合并与 9 组保持分开及 2 项保留实体，且部分合并后再规划合并组为 0、不触发单别名误并；全部失效条件（目标/源不在组内、自合并、源重叠、空源、重复目标、重复组、非法版本、成员不一致、作用于兼容组回退待复核、不存在组）与中途部分子集重跑各有独立用例且 PASS|
|V4|PRE_MERGE|S5|Go 单元测试|go test -count=1 -v ./internal/knowledge/usecase -run '^TestGraphAlias' 与 ./cmd/normalize-knowledge-graph -run '^TestNormalizeCLI'|预览零写、默认不加载内置清单、错误/空摘要与预览后漂移零写、管线忙（busy/recovery_required/destructive_busy）零写、超 5000 实体或 300 组拒写、非候选无关单实体不查来源而全合并剩单目标+加载清单时拉取清单目标来源并判 already_satisfied（InvalidOverrides==0）、中途失败/取消组间停并报进度、重跑先预览再只处理剩余组；CLI `--overrides=embedded`/文件/`-`、坏文件报错与缺 `--expect-plan` 拒写均 PASS|
|V5|PRE_MERGE|S6|Go 单元测试|go test -count=1 -v ./internal/knowledge/repository/lightrag -run '^TestGraphAliasClient'|4 个端点（label/list、graphs、pipeline_status、entities/merge）路径、query 转义（`+`/`/`/中文）、请求体、`X-API-Key` 与 `LIGHTRAG-WORKSPACE` 头正确；null/空白标签拒收；`/graphs` 多节点精确匹配 `entity_id` 且缺失报 ErrNotFound；合并校验 status=="success" 与非空 data、409/400/5xx 映射与 graph_merge 操作；独立合并超时真实生效（如 Timeout=50ms、MergeTimeout=300ms 对 150ms 慢响应读超时而合并成功）与 context 取消生效|
|V6|PRE_MERGE|S8|Go 部署测试|go test -count=1 -v ./deploy|按段断言（引导语除排除项外及全部示例不含产品名、排除项含 `XiaoLanHe-Knowledge-v1`/`XiaoLanHe`/`小蓝盒`、命名规则含复用同一名称、示例无 `赛博朋克 2077` 空格漂移）改前失败、改后通过；负向反例与原有路径/分块正反例通过；根 Dockerfile 构建并复制 `/normalize-knowledge-graph` 断言通过|
|V7|PRE_MERGE|S9|本地与 GitHub|make pr-check BASE_REF=origin/master，随后 gh pr view 检查状态|本地通过，Repository checks 成功，PR 开启且 autoMergeRequest 为空|
|V8|ROLLOUT|S2|线上 ECS|部署后在应用容器运行 eval-live --run-live --case-type kb_recall --enable-judge，连续两轮并保存原始输出|两轮均覆盖 golden-kb-01 至 golden-kb-12（TotalLive==12、PassedLive==12、0 串游戏、0 禁用词），且 git diff 确认 golden/cases.go 与通过阈值未改|
|V9|ROLLOUT|S7|线上 ECS|先线上预览并将结果与 17 组清单交用户审阅批准；备份 lightrag 库、核验 SHA-256 并在临时库预演完整还原（AGE 节点/边与向量表行数核对）；带批准摘要与清单执行 `--apply`；再预览并复跑 V8|再预览合并组与失效清单均为 0，小蓝盒(Slay the Spire) 与 玛莲妮亚 拆分消失，保持分开项（愤怒、准备就绪、精算赌博、消耗(Consume)、护符槽(Charm Notch)）均仍独立存在，复跑 V8 12/12 全过|
|V10|ROLLOUT|S10|线上 ECS|将仓库 `deploy/lightrag/entity_types_game.yaml` 同步至 ECS 宿主机并重启 `deploy-lightrag-1`|宿主机与容器内 `/app/prompts/entity_type/entity_types_game.yaml` SHA-256 与仓库一致，容器健康，日志无提示词加载错误|

V1、V6 要求先红后绿并记录失败输出。每条 PRE_MERGE `-run` 须记录实际执行并 PASS 的用例数（>0），零执行或仅编译不计为通过。PRE_MERGE 阶段不对线上执行规整，不触发部署。

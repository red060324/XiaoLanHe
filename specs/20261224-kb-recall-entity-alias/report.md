# 交付记录

|E|对象|状态|数量|证据|
|---|---|---|---|---|
|E1|T1|DONE|1|client.go Search 载荷新增 max_entity_tokens=6000、max_relation_tokens=8000、max_total_tokens=30000，先红后绿|
|E2|T2|DONE|14|新增 entity/alias_plan.go、alias_plan_test.go 与 17 组内置清单 alias_overrides.json 及独立 R6 夹具测试|
|E3|T3|DONE|12|新增 lightrag/graph_alias.go（含 MergeTimeout 与 graph_merge）、usecase/graph_alias.go、cmd/normalize-knowledge-graph 与根 Dockerfile 打包|
|E4|T4|DONE|14|修订 deploy/lightrag/entity_types_game.yaml（去引导语产品名、排除项禁信封头与产品名、强制同名、统一赛博朋克2077空格）与按段正反例及 Dockerfile 断言|
|E5|T5|DONE|1|本地 make pr-check BASE_REF=origin/master 通过；已推送分支并开启 PR（未启用自动合并）|
|E6|T6|TODO|0|待用户批准合并部署后同步提示词、重启 LightRAG 并连续两轮运行线上 kb_recall 12 题|
|E7|T7|TODO|0|待线上预览与 17 组清单获用户再次批准、完成备份与临时库还原预演后执行|
|E8|V1|PASS|1|先红（client_test.go:768 报 max_total_tokens=12000 缺实体/关系预算）后绿（TestSearchUsesFixedCapsAndDropsUnmanagedEvidence PASS）|
|E9|V2|PASS|12|go test -count=1 -v ./internal/knowledge/entity -run '^TestPlanGraphAliasMerges$' 全部 12 组子用例 PASS|
|E10|V3|PASS|14|TestGraphAliasOverrides（13 组子用例，含部分合并幂等与 11 类失效）与 TestEmbeddedOverrides（独立 R6 17 组 39 实体夹具）全部 PASS|
|E11|V4|PASS|9|TestGraphAliasService（6 组子用例）与 TestNormalizeCLI（3 组子用例）全部 PASS|
|E12|V5|PASS|3|TestGraphAliasClientEndpointsAndContracts（3 组子用例，含 4 端点、契约拒收、50ms/300ms 对 150ms 慢响应读超时合并成功与取消）全部 PASS|
|E13|V6|PASS|14|先红（observability_config_test.go:138 报引导语含小蓝盒）后绿（go test -count=1 -v ./deploy 全包 PASS，含正例、12 项负向反例与根 Dockerfile 校验）|
|E14|V7|PASS|1|make pr-check BASE_REF=origin/master 全套检查通过，待推送分支开启 PR 并核验 GitHub Repository checks|
|E15|V8|TODO|0|待合并部署后于线上应用容器连续两轮执行 eval-live kb_recall|
|E16|V9|TODO|0|待线上预览审批、备份与临时库还原预演后执行 --apply 与再预览复跑|
|E17|V10|TODO|0|待合并部署后同步 entity_types_game.yaml 至 ECS 并重启 deploy-lightrag-1 核验 SHA-256 与健康|

## 变更与验证

- 基线：`9b49c3efc5c0fc5d81ab6ae895ba8a1038716d96`（分支 `feat/kb-recall-entity-naming`）
- 文件变更：
  - AC1：`internal/knowledge/repository/lightrag/client.go`、`internal/knowledge/repository/lightrag/client_test.go`
  - AC2：`internal/knowledge/entity/alias_plan.go`、`internal/knowledge/entity/alias_plan_test.go`、`cmd/normalize-knowledge-graph/alias_overrides.json`、`cmd/normalize-knowledge-graph/overrides_test.go`
  - AC3：`internal/knowledge/repository/lightrag/client.go`、`internal/knowledge/repository/lightrag/graph_alias.go`、`internal/knowledge/repository/lightrag/graph_alias_test.go`、`internal/knowledge/usecase/graph_alias.go`、`internal/knowledge/usecase/graph_alias_test.go`、`cmd/normalize-knowledge-graph/main.go`、`cmd/normalize-knowledge-graph/main_test.go`、`Dockerfile`
  - AC4：`deploy/lightrag/entity_types_game.yaml`、`deploy/observability_config_test.go`
- 先红后绿证据：
  - V1 RED：`client_test.go:768: request=map[string]interface {}{"chunk_top_k":12, "include_references":true, "max_total_tokens":12000, "mode":"mix", "query":"guide", "top_k":20}` -> 改后 PASS（1/1）。
  - V6 RED：`observability_config_test.go:138: invalid lightrag/entity_types_game.yaml: entity_types_guidance intro must not mention brand name "小蓝盒"` -> 改后 `./deploy` 全包 PASS（含 12 项负向反例与根 Dockerfile 校验）。
- 线上未执行的验证（ROLLOUT）：V8、V9、V10 尚未执行，均以用户批准合并/部署及对线上预览与 17 组清单的二次批准为前提。

## 发布与风险

- 架构边界：纯规则位于 `internal/knowledge/entity`，编排位于 `internal/knowledge/usecase`（仅依赖跨仓储边界接口 `GraphAliasStore`），HTTP 细节与 DTO 隔离于 `internal/knowledge/repository/lightrag`，CLI 入口仅做参数解析、信号处理与 JSON 输出；助手保持只读。
- 保留债务：既有实体描述文本中残留的 `《小蓝盒》` 与跨游戏同名实体合并（7 个）不在本次范围；`golden/cases.go` 与通过阈值未改。
- 上线授权：本轮仅提 PR，不合并、不触发自动部署、不对线上图谱执行任何写入。合并部署与线上规整均需用户再次明确批准。
- 回退方案：查询预算变更撤销提交即回退；线上图谱规整执行前须在 ECS 执行 `pg_dump` 备份与临时库 `pg_restore` 还原预演（若 AGE 扩展不兼容则切换冷备），确认可回滚后方可 `--apply`。

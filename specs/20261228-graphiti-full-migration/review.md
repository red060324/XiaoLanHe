# 评审记录

## 原始范围判断

|B|输入摘要|读者|首次判断|
|---|---|---|---|
|B1|c7df96278333ca4add92ca9aa8665fe744035dad260b540e82a8929dbdbf02ff|Blind Scope Reader (8c9445b3)|最小结果：阶段1扶正Graphiti+FalkorDB为唯一默认引擎、补齐侧车CI自动部署与前端图谱链路；阶段2以现有26款验证与PG/FalkorDB热备为基线，从代码、配置与杭州ECS彻底下线清理LightRAG引擎/旧基建/AGE，保持26款74篇461章数据与重启完整性不退化。必须保留：现有26款生产数据与服务能力、清理前PG+FalkorDB热备、共享2G ECS同机其他服务与内存安全边界、阶段3延后的内部符号稳定、不花百炼费用重跑44题的成本红线。无法推出：45款扩容、阶段3内部符号大重构、付费重跑44题或重抽图谱、保留双引擎回退开关、超出补齐链路的图谱写操作或UI大改、ECS升配或拆服。未知事项：Milvus归属、PG与AGE耦合及更换镜像影响、阶段1/2与阶段3边界切分、侧车CI构建与2G内存约束、前端图谱缺失控件与文案清单、混合默认值完整盘点、热备落盘与免付费放行核验、同机邻居服务隔离。|

## 分阶段意见

|J|阶段|摘要|读者|结论|理由|
|---|---|---|---|---|---|
|J1|research|427edbb09e443b24ab6a273828d64eee57f5822f32c6d3ead6b5ae6e2e983d3c|Migration Research Reviewer (88b81adc)|RESOLVED|首轮调研指出4项BLOCK：1）遗漏Dockerfile#L21,L31及deploy/{observability_config,release_workflow,ci_workflow}_test.go与check_lightrag_compose对normalize-knowledge-graph与LightRAG的硬依赖；2）listGames()受catalog默认limit=20截断且图谱缺Graphiti 7类实体映射、GraphSearchInput gameCode与边valid_at/invalid_at透传决策；3）遗漏config.go#L660,L756与TruthStore缺CountDocumentsByStatus、Grafana依赖SetLightRAGBackend及lightragOperations允许表；4）缺ecs-2g.env两阶段迁移、check-deploy-needed排除tests、容器标签指纹对比、graphiti先于xiaolanhe重启、requirements.txt构建与falkordb swap风险。已全部补充实证并更新至新版research.md（含R2/R4-R9/R11/R13-R24与全部风险反例）。|
|J2|research|546cbb568f951f5e9bca87ccf4ef32cc35767a7d16d1b8d1514016723d49a618|Migration Research Reviewer (88b81adc)|RESOLVED|原版 research 已获 PASS；随后因 scope 复核（J3）发现 research.md 中 7 容器限额算术误差（2052m 应为 1932m）及夹带 wiki.LightRAGAdminAPI / --wait-lightrag 重命名与扩容表述，已按 J3 修订并提交新版 research 摘要重新复核。|
|J3|scope|9529fbb77b7394f8d40655877d6a214cc248da2076fd4713db03fa3c5ad50d97|Blind Scope Reader (8c9445b3)|RESOLVED|二轮范围复核指出 2 项 BLOCK 及 1 项溯源补全：1）修正 I7 与 research.md 旧 7 容器总限额 2052m->1932m、明示相对运行态 6 容器 +120m（1420m->1540m）并剔除「为后续扩容留余量」表述；2）从本轮移除 wiki.LightRAGAdminAPI 与 cmd/ingest-steam 既有等待标志改名，归入 Non-Goals 与 I9（阶段 3）；3）补齐 I8 来源列 R10 R21 与 R18 的 README.md#L50 定位。已全部修订并重算 research 与 scope 摘要提交复核。|
|J4|research|af10ef287d2c06bc3456471f4474bdbef99af2366920cfa725368568392ba461|Migration Research Reviewer (88b81adc)|PASS|独立调研复核确认修订后的 7 容器算术（1932m）、6 容器运行态差值（+120m 至 1540m）、阶段 3 边界（wiki.LightRAGAdminAPI 与 ingest-steam 标志）及 R18 的 README.md#L50 定位均准确无误。|
|J5|scope|8995d696d35a65bd97d7e977c274d9b3a5c4d78ba9ae8f77f08a1646904fc857|Blind Scope Reader (8c9445b3)|PASS|同一盲审读者确认 BLOCK-1、BLOCK-2 与 I8/R18 溯源已彻底修复，I1–I9 与 B1 及 U1–U4 严格一致且无阶段 3 偷渡，I10 正确排除出 AC，Round 1 全部 8 项未知事项已核实关闭。|
|J6|product|b29f7c84f50e7791e6eead760149fcfcb191e8071b1432d87de180cb96559654|Migration Product Reviewer (e2909d21)|RESOLVED|首轮产品复核提出 4 项 BLOCK：1）遗漏 AdminTools.tsx /admin/graph?game=<slug> 详情深链入口与初始兜底选项；2）multi:false 构图与 edgeReducer 会吞掉或染蓝同对历史/有效边；3）缺空游戏无字面量「*」、全局视图双重置、GraphSearchInput gameCode 联动、竞态保护与错误重试；4）缺窄屏游戏下拉宽度限制与回退列表防遮挡。已全部在 plan.md、tasks.md、test-plan.md 与 spec.md S3/AC3 补齐并重算 final 摘要。|
|J7|technical|b29f7c84f50e7791e6eead760149fcfcb191e8071b1432d87de180cb96559654|Migration Technical Reviewer (dc1dee87)|RESOLVED|首轮技术复核提出 5 项 BLOCK：1）graphiti 构建失败缺 xlh-graphiti:local 固定名、rollback 标签、45s 预算与失败自动回滚；2）scp-action 路径、原子切换顺序、LC_ALL=C 固定序摘要、deploy/._graphiti 路径与动态 ps -q；3）Search 降级 PG 口径不唯一、%v 吞错误链与外部单测 Metrics 注入；4）同节点对双边去重与 edgeReducer 染色；5）FalkorDB BGSAVE/pg_restore -l/Compose 备份/全库 age 检查/零拉取切 PG 与 xiaolanhe XLH_GRAPHITI_API_KEY:?。已全部解决并重算 final 摘要。|
|J8|test|b29f7c84f50e7791e6eead760149fcfcb191e8071b1432d87de180cb96559654|Migration Test Reviewer (00c597c9)|RESOLVED|首轮测试复核提出 7 项 BLOCK：1）CountDocumentsByStatus 真库 0 跳过验证、Health 双归零与 Search 降级错误口径；2）V1 补齐旧变量回退、空 LLM URL、prod 默认 HTTPS 与两 CLI 构造单测；3）V2 URL 感知 curl 5 分支与自动回滚；4）V3 Go 线级 validAt/invalidAt、jsdom 构图单测与 AdminEvalPage 挂载；5）V5 基线 PG 17+AGE 真实建图演练、middleware.yml、6 缺键反例与 smoke-product.sh；6）V6 纳 ingest-steam 标志测试、LightRAGAdminAPI 编译断言与跳过披露；7）V7/V8 备份可读性校验与 V8 零百炼费用观测口径（禁调 search/chat）。已全部补齐并重算 final 摘要。|
|J9|product|6afd06fdcc757d712786d63729193183e532e65ab486e307ac6a0ad672042f59|Migration Product Reviewer (e2909d21)|PASS|产品复核确认 4 项 BLOCK 与全部细节建议均已解决：AdminTools.tsx /admin/graph?game=<slug> 详情深链与兜底选项、同节点对有效边优先+历史边染色与抽屉展示、状态转换/无字面量「*」空态/竞态保护与重试、窄屏防溢出与 4 页零 LightRAG 文案，无范围偷渡。|
|J10|technical|6afd06fdcc757d712786d63729193183e532e65ab486e307ac6a0ad672042f59|Migration Technical Reviewer (dc1dee87)|PASS|技术复核确认 B1–B5 与 6 项实施细节均已解决：xlh-graphiti:local 锚点与失败自动回滚、精确 8 文件原子暂存与 LC_ALL=C 指纹、Search 降级错误分类与 Config.Metrics 注入、同对双边构图、ROLLOUT 热备可读性/零拉取切 PG 与双必填键；实施提醒（首次无 deploy/graphiti 时守卫 mv 及自动回滚 20s 限时后仍 exit 1）将在 T2 落码执行。|
|J11|test|6afd06fdcc757d712786d63729193183e532e65ab486e307ac6a0ad672042f59|Migration Test Reviewer (00c597c9)|PASS|测试复核确认 BLOCK-1 至 BLOCK-7 全部解决：CountDocumentsByStatus 真库 0 跳过、V1/V2/V3/V5/V6 防假阳性反例完备、V7 备份可读性门禁与 V8 严格零百炼费用只读验收口径清晰无歧义。|

- Approval: 6afd06fdcc757d712786d63729193183e532e65ab486e307ac6a0ad672042f59 用户于 2026-12-28 交互确认批准本规格方案，授权执行 T1–T6 编码、隔离 PG 切库演练、本地验证并开 PR；PR 合并及 ECS T7–T8 上线清理需另行确认。

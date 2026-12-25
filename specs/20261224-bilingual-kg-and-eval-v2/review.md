# 评审记录

## 原始范围判断

|B|输入摘要|读者|首次判断|
|---|---|---|---|
|B1|487d3af4b509fc8f8b6aaf240765241a26ec4fd27f4c620bafa24ba12374fffe|reader-scope-v2|核心是双线标准化：修复中英实体分裂且保留英文可检，同步建立分节点公认指标、候选构建法与开源框架选型，并严格审计现有评测集。|

## 分阶段意见

|J|阶段|摘要|读者|结论|理由|
|---|---|---|---|---|---|
|J1|research|563142d3ed6834c9ff9ec373ee6ca15f5bb828d430eae77d2cb31a25f2c0185f|reader-research-v2|RESOLVED|初版存在 4 项阻塞：R3 行号误标及漏记候选筛选/覆盖校验器、R7 缺行号与空集 Precision 缺陷、R4/R5 未实测 DashScope JSON 模式兼容性及漏记全/半角括号冲突、30 组镜像未复核类型描述及旧单测/旧节点边界。已通过 ECS 只读实测与源码核对补齐。|
|J2|research|a5d86153de8f89c8bfac96bbd68f8d0278d53bc22c460928f7cfa585827ce18a|reader-research-v2|RESOLVED|第 2 轮已 PASS；随后按范围评审要求补充全量 70+32 题审计（R14）与 `assistant_e2e` 缺禁词校验（R15）并修正两处微行号，需基于新版 `research` 摘要复核。|
|J3|scope|4d0d1dc7f6590ec45d93d1b4beb20840eab7834d796d031e590e1cd0eeb5ad43|reader-scope-v2|RESOLVED|初版范围 5 项阻塞已全部修订：1）将未端到端验证的 Compose JSON 开关拆为 `I8 PROPOSAL`；2）将未获用户确认的 6 组 Apex 歧义数据拆为 `I9 PROPOSAL`，`I2` 仅交付机制与已复核 30 组自动规则；3）将 Promptfoo 拆为 `I10 PROPOSAL`，`I6` 直接复用 Go `eval-live` 并补齐 `docs/reference/evaluation-standard.md`；4）补齐 70+32 题全量审计证据（R14）与生成层禁词指标（R15/`I5`）；5）在 `I3` 显式写明 88 组旧裸中文节点英文搜索盲区待用户确认。|
|J4|research|201cb1ffc922f1c737824468f0137b897f50d0cca29df440bb783bccb330caa4|reader-research-v2|PASS|复核新增 R14（70 离线 + 32 线上黄金集全量盘点）与 R15（`assistant_e2e` 缺禁词校验）均与源码一致，提案与旧节点边界清晰；提示定方案阶段用正向 `ExpectedTier` + 关键词确保防误拒题可证伪。|
|J5|scope|d5c66a3f21c587d23d6b2805cd3c624a245c59e250db4003567637b1cd4759d1|reader-scope-v2|PASS|上轮 5 项 BLOCK 均已逐条闭环：I8/I9/I10 剥离为不入 AC 的独立 PROPOSAL；I1-I7 精准覆盖双语提示词、镜像归并/跨语言覆盖机制、图谱健康观测、四层公认指标、12 道 cap-* 能力集与规范文档；I3/I7 完整守住单游戏隔离、物理备份、基线冻结、助手只读与 2G ECS 零新增常驻服务红线，并显式披露 88 组历史裸中文节点英文搜索盲区待用户确认。|
|J6|product|beee1300fa8498b3954bda6367c3c1f0757b82fd2bf5863f2974315362d34c93|reader-product-v2|RESOLVED|初版产品终审 3 项 BLOCK 已全部修订：1）`cap-pref-02` 补齐 `ExpectedDisliked:["soulslike"]` 并收紧对话消除 `rpg` 歧义、`MinPrecision` 提至 0.8 对齐线上 Prompt；2）改写 `cap-kb-04`/`05`/`06` 消除题干泄答案与信封头免费命中并统一中英混合题干；3）收紧 `cap-e2e-01`/`02` 禁词防误杀诚实拒答且诚实标注 Judge 依赖，`cap-e2e-04` 补齐 `T0_DIRECT`+`DIRECT_CHAT`，并吸收提示词示例双语一致、`--full-type-scan` 冲突退出码、失败部分报告与前端 `limit=50` 备注。|
|J7|technical|beee1300fa8498b3954bda6367c3c1f0757b82fd2bf5863f2974315362d34c93|reader-technical-v2|RESOLVED|初版技术终审 5 项 BLOCK 已全部修订：1）`GraphTypeSnapshot` 改为独立 8 MiB 有界解析与阶梯降级且空 `entity_type` 归 `UNKNOWN`，规避 2 MiB 上限与 `Graph()` 默认值污染；2）固化四阶段规整状态机、双键空间覆写 fail-closed 校验与 `pickCanonicalTarget` 三段固定优先级，确保 `Targets ∩ Sources == ∅`；3）`eval-live` 增补 PG `pg_try_advisory_lock` 跨进程互斥、`signal.NotifyContext` 取消、`--label<=96` 校验与 `plannedSlots` 分母口径；4）`overallPrecision` 扩展至 6 维并拒绝 `NaN`/`Inf`；5）补齐 `pg_basebackup -X stream` 双库维护窗口、校验与三容器恢复步骤。|
|J8|test|beee1300fa8498b3954bda6367c3c1f0757b82fd2bf5863f2974315362d34c93|reader-test-v2|RESOLVED|初版测试终审 4 项 BLOCK 已全部修订：1）固定 AC1 测试文件路径、补齐整份 YAML 零全角括号与 JSON 合法校验，`V7`/`V8` 改为整包回归并补 `V8` 禁词未命中正向分支，强制锚定 `^Test...$` 与零 `[no tests to run]` 核验；2）`V2`–`V5` 补齐截断回退、链式收敛 `Targets ∩ Sources == ∅`、跨游戏双节点/同主名阻断/非法跨语言覆写与合并后幂等；3）`V10` 使用 3/3·1/3·0/3 混合夹具保证 `pass@1`/`pass@k`/`pass^k` 互异并抽离 `runCLI`，`V11` 补齐 12 题全部硬契约；4）`V6` 补全全部健康指标与空图谱零除防护，`V12` 补齐 `--seed --run-live`。|
|J9|product|bc461c082b1ded2315688d5dec57f298082d9bfac1074c129ae2cc48f963549e|reader-product-v2|PASS|复核修订版 final 摘要确认上轮 3 项产品 BLOCK 及全部非阻塞建议均已闭环：cap-pref-02 补齐 ExpectedDisliked 并对齐线上 Prompt 与 0.8 精确度门槛；cap-kb-04/05/06 消除泄答案与信封头免费命中并真实覆盖多跳与跨语言中文规范召回；cap-e2e-01/02 收紧肯定式禁词并如实界定 Judge 忠实度依赖，cap-e2e-03/04 补齐近边界防误拒与 T0 只读路由硬断言；U1–U4、全部用户/运维入口、失败恢复、88 组旧节点盲区披露及 I8/I9/I10 隔离红线完整无遗漏。|
|J10|technical|bc461c082b1ded2315688d5dec57f298082d9bfac1074c129ae2cc48f963549e|reader-technical-v2|PASS|上轮 5 项技术阻塞全部闭环：AC3 已以独立 8 MiB 有界解析与 1000→500→200 降级消除 2 MiB 硬上限及 UNKNOWN 漏报风险；AC2 固化三段 pickCanonicalTarget、双键空间覆写校验及 Stage A→B→C 确定性状态机确保 Targets ∩ Sources == ∅ 与幂等；AC4 补齐 6 维 overallPrecision、NaN/Inf 防护、PG 跨进程咨询锁、signal.NotifyContext、--label<=96 及 pass@1 规划槽位分母；T8 补齐 -X stream 物理备份校验与双库三容器回滚顺序；Clean Architecture、助手只读与 I8/I9/I10 隔离无违规。|
|J11|test|bc461c082b1ded2315688d5dec57f298082d9bfac1074c129ae2cc48f963549e|reader-test-v2|PASS|上一轮 4 项测试 BLOCK 及 2 项补强建议已全部闭环：固定 AC1 校验测试路径并要求 -count=1、^Test...$ 锚定与整包回归消除零执行假阳性；补齐跨语言镜像链式收敛（Targets ∩ Sources == ∅）、截断回退、跨游戏/歧义/非法覆盖 fail-closed 与合并后幂等；V10 以 3/3·1/3·0/3 混合夹具与 runCLI 退出码 2 保证 pass@1/pass@k/pass^k 可证伪，修正 cap-e2e-01 肯定式禁词并锁死 V11 能力集契约与旧 32+70 题回归；V6 覆盖全量健康指标/零除无 NaN/超限降级，V9 覆盖 6 维精确度与 NaN/Inf 拦截，V12 补全 --seed --run-live；PRE_MERGE 零线上触碰且无 I8/I9/I10 越界必测。|

- Approval: bc461c082b1ded2315688d5dec57f298082d9bfac1074c129ae2cc48f963549e 2026-12-25 13:13 用户明确回复“批准”，按 AC1–AC5 实现并提 PR（接受 88 组历史裸中文节点边界，暂不包含 I8/I9/I10，先不合并，线上 --apply 留待合并后单独授权）

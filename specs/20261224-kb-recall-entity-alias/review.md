# 独立复核

|B|输入摘要|读者|首次判断|
|---|---|---|---|
|B1|83ae3670ff24e3ab61e83235eb88308bfca7c9cd348b5412588f7b64067e2e40|reader-scope4|本轮新增确定性图谱规整命令与防复发提示词修正、优化kb-01/kb-07召回并附14组归属草稿；代码验证后只提PR不合并，线上规整待审批后先备份再执行。（此前 reader-scope3 首轮判断已保留于历史记录）|

|J|阶段|摘要|读者|结论|理由|
|---|---|---|---|---|---|
|J1|scope|c688dac109d8e22b61138b2acedb8fb96d1d10cfd3c30fc83a2f7c59e6c9daee|reader-scope3|RESOLVED|首版范围核对曾通过；后续随调查修订由 J4/J6 重新核对新版 scope 摘要。|
|J2|research|4cf7d255139c451103b896de9e8096a1a815e712d24995cc8189631804fcda8a|reader-research2|RESOLVED|原 BLOCK 四项已全部补齐：完整复现 12 题评测规则并对照 3k/4k/6k 四组预算（选用 6k/8k/30k 消除正文掉落与助手图谱削减）；全量扫描 1750 标签并收紧词边界规则，将 Prepared+/Calculated Gamble+ 移入待复核（共 16 组）并逐一核查全部 88 组单别名对；R10 补齐全部 16 组分类与蛇之戒描述偏差；新增 R11 记录信封头 XiaoLanHe-Knowledge-v1 与示例差异并修正 R4 行号与调用链。|
|J3|research|1191b4398abba51a4063c269bacbfe974fbfd25f4e44a204df186b052b1c8975|reader-research2|RESOLVED|已实测核对 电击(Zap) 与 电击(Zap/Zap+) 线上描述，并将词边界收紧为仅限空格/逗号/冒号/连字符（排除 + 与 /），使 电击 移入待复核（共 104 兼容组 / 17 待复核组），并同步 probe-scripts.md 为严格版脚本可复算一致。|
|J4|scope|24a886b40d79d4e690f072370af7e315518594d24f79b9f181c298a607c3e0d0|reader-scope3|RESOLVED|已按意见将词边界排除 / 与 +，电击(Zap)/(Zap/Zap+) 移入待复核并同步 spec.md/research.md/evidence 为 104 兼容组与 17 组待复核清单草稿，同步 probe-scripts.md 严格口径。|
|J5|research|a3e1ebc635ca35ce775e0f8915b40c58a7d4a09f9e655ea1c6c6cbb708adaea6|reader-research2|RESOLVED|上版曾通过；因 evidence/probe-scripts.md L135 将 Python 正则字面量拆为等价字符串拼接以通过 check-doc-links.sh，由后续 J 行重新复核新摘要。|
|J6|scope|1eb84559ac0e1cc564f208aaaadf50e1b4299f5dd84aaddae4554947787dbb3b|reader-scope3|RESOLVED|上版曾通过；随 probe-scripts.md 1 行等价正则转义更新 scope 摘要，由 reader-scope4 重新复核。|
|J7|product|045a691a980d289471ee64a7a47ec4e42c4f5f3bdfeab0e2e2b507c6940739f3|reader-product|RESOLVED|已解决全部 3 项 BLOCK 与建议：清单优先于自动兼容并对部分合并留存集合做幂等保护（阻断单别名误并）；默认不加载内置清单并支持 --overrides=embedded/文件/-；新增 S10/V10 闭合提示词同步至 ECS 与重启 LightRAG；补齐 17 组完整成员名、观者(Silent) 标注、预览分类/风险计数与裸名小蓝盒防护。|
|J8|technical|045a691a980d289471ee64a7a47ec4e42c4f5f3bdfeab0e2e2b507c6940739f3|reader-tech|RESOLVED|已解决全部 5 项 BLOCK 与建议：清单留存集与中途子集幂等；小蓝盒主名排除出普通分组且拦截空别名；新增 StrictSingleGameCode 与独立 PipelineBusy 查 busy/recovery_required/destructive_busy；补全 PG17+AGE 备份校验、临时库还原预演与冷备降级及干净重建回滚；保留既有 graph.go 方法并新增 4 个严格方法、120s 独立合并超时、节流与信号组间退出及 graph_merge 指标。|
|J9|test|045a691a980d289471ee64a7a47ec4e42c4f5f3bdfeab0e2e2b507c6940739f3|reader-test|RESOLVED|已解决全部 6 项 BLOCK 与建议：V3 用独立硬编码 R6 17 组 39 实体夹具并覆盖全部 10 类失效与部分合并重规划；V2 补齐空别名/非截断前缀/ss-us-is/全截断/无来源/小蓝盒边界；V5 覆盖 4 端点并已在 LightRAG 1.5.7 源码核实 merge 与 pipeline_status 响应结构写入 plan.md；V4 补漂移/容量/候选数/CLI 门禁；V6 按段断言正反例并校根 Dockerfile；V8 去外部未定义批次引用、V9 修正先预览审批再备份预演再执行并验保持分开项。|
|J10|product|8e2cd1e69542b5f8deb5758a85b6e421faa8fa7ddf21925b87a72cc492edea5d|reader-product|RESOLVED|已将已加载归属清单 names 中且存在于标签列表的实体纳入 UseCase.Plan 候选来源拉取集合，并在 V4 补全合并剩单目标重预览 already_satisfied（InvalidOverrides==0）用例。|
|J11|technical|8e2cd1e69542b5f8deb5758a85b6e421faa8fa7ddf21925b87a72cc492edea5d|reader-tech|RESOLVED|已解决 2 处缺口：候选来源拉取集合纳入已加载清单 names 且补中途子集 sources 过滤说明；lightrag.Config 新增可选 MergeTimeout，底层 http.Client.Timeout 与 ResponseHeaderTimeout 取 max(Timeout, MergeTimeout) 并由单次请求 context 分别施加读/合并超时，V5 补 50ms/300ms 对 150ms 慢响应真实断言。|
|J12|test|8e2cd1e69542b5f8deb5758a85b6e421faa8fa7ddf21925b87a72cc492edea5d|reader-test|RESOLVED|上版曾通过；随 plan.md 与 test-plan.md 补入候选清单单实体来源与独立合并超时断言，请针对新 final 摘要复核确认。|
|J13|product|471b760c6c4fac843e29b14b1b8c10ae2a0942833c18e128eb0b75c3910da4b7|reader-product|RESOLVED|上版曾通过；随 probe-scripts.md 1 行等价正则转义更新 final 摘要，由后续 J 行复核确认。|
|J14|technical|471b760c6c4fac843e29b14b1b8c10ae2a0942833c18e128eb0b75c3910da4b7|reader-tech|RESOLVED|上版曾通过；随 probe-scripts.md 1 行等价正则转义更新 final 摘要，由后续 J 行复核确认。|
|J15|test|471b760c6c4fac843e29b14b1b8c10ae2a0942833c18e128eb0b75c3910da4b7|reader-test|RESOLVED|上版曾通过；随 probe-scripts.md 1 行等价正则转义更新 final 摘要，由后续 J 行复核确认。|
|J16|research|d7efa2819ded3155bf926931c58c8182884b29ebd772f824ac8472d2e60dcbc2|reader-research3|PASS|核实 probe-scripts.md L135 正则字符串拼接与原字面量逐字符等价、ast.parse 与 check-doc-links.sh 均通过，research.md 与 evidence/ 整体自洽。|
|J17|scope|125bef4612b324bfbacfbc2a8c7130925d55e4ef68d781b2599786cd07cf14df|reader-scope4|PASS|I1-I10 完整覆盖 U1-U6 且守住全部红线，14->17 组系收紧词边界降低误并，无越权范围。|
|J18|product|f5825205958a0c5e608f1bd43142d4d0b80f867d451daf9377cb0059edec0f03|reader-final2|PASS|与 471b760c 相比仅 probe-scripts.md 1 行等价正则转义，无语义漂移；产品范围、17 组清单、默认不加载与 ROLLOUT 门禁闭环。|
|J19|technical|f5825205958a0c5e608f1bd43142d4d0b80f867d451daf9377cb0059edec0f03|reader-final2|PASS|Clean Architecture 分层、严格单游戏、部分合并幂等、4 端点严格契约、MergeTimeout 隔离与 PG17+AGE 备份预演均闭环。|
|J20|test|f5825205958a0c5e608f1bd43142d4d0b80f867d451daf9377cb0059edec0f03|reader-final2|PASS|V1-V10 与 S1-S10/AC1-AC5 映射完整，独立 R6 17 组夹具、先红后绿与 ROLLOUT 断言均闭环。|

历史批准记录：2026-12-24 用户回复「ok」明确批准 final 471b760c6c4fac843e29b14b1b8c10ae2a0942833c18e128eb0b75c3910da4b7 实施代码与测试并提交 PR（不合并、暂不执行线上规整）。随后仅因 check-doc-links.sh 误判代码围栏内 Python 正则，将 evidence/probe-scripts.md L135 拆为等价字符串拼接（spec/plan/tasks/test-plan 零语义变更），并经 reader-research3、reader-scope4 与 reader-final2 独立复核通过。

- Approval: f5825205958a0c5e608f1bd43142d4d0b80f867d451daf9377cb0059edec0f03 2026-12-24 承接用户对同版方案（原 final 471b760c）的「ok」实施与提 PR 批准（仅含 probe-scripts.md L135 等价正则转义，无规格/计划/任务/测试语义变更；未授权合并或线上规整）。

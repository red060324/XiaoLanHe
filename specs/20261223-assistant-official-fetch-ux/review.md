# 评审记录

- Approval: 50b5fed570debc0c82138b130e565d1aa4f496ddc98b4c7e28b6f8ab2cbea343 user 2026-12-23 批准

## 原始范围判断

|B|输入摘要|读者|首次判断|
|---|---|---|---|
|B1|1c5eeed81610e501c25c5543fbc5e1dbcbf410a6e43e505cb26b68abd713be9d|Blind Scope Reader|必做交付（U1–U5 + R1–R9，方案 A）：(a) TavilySearch 启用 include_raw_content（0 额外 credit、4 MiB 上限、反爬过滤与 <=2500 runes 截断，且独立于 EffectiveExcerpt 避免膨胀 T4 工具 JSON）；(b) T2 热路径在 Tavily 活跃且未降级 SearXNG 时跳过 naive，先排除 steamdb.info 与非优先外语路径后最多 2 篇走单次批量 Tavily Extract（逐 URL 独立 SSRF 校验 + 共享 Redis PageCache + 部分成功）；(c) 保留 naive 并修正为浏览器 UA 专供无 Tavily/SearXNG 降级/T4 兜底；(d) telemetry 增补低基数 empty_shell 分类（零反向依赖）；(e) 全场景（stable+recent）双语官网优先 Triage 规则与 XLH_SEARCH_MAX_RESULTS 默认 5→8；(f) ChatMessageList 透传 deepSearch 区分 T2/T4 折叠栏文案、aria-label 与 pageCount。不做代理、不删 naive、不引浏览器爬虫、不做 /admin/eval。|

## 分阶段意见

|J|阶段|摘要|读者|结论|理由|
|---|---|---|---|---|---|
|J1|scope|67d5d7a2eec73e92bf2f6a9fa24e79bdf73582d3a0b3c7f760d15f6729be7e54|Blind Scope Reader|RESOLVED|Round 1 范围评审 PASS（无范围蔓延）；其两条非阻塞提示（对齐 adapter 构造默认 maxResults=8、明确 T1 vs T2 已联网检索条件）及下述 Technical/Test 修复已一并修订进 Round 2 spec/plan，需按新 scope 摘要复核。|
|J2|product|a49c438904bffa2bd40e25585d2334383c797393e72236141c0e56eb1b41d8f1|Product Spec Reviewer|RESOLVED|Round 1 产品评审 PASS；其非阻塞提示（deepSearch=false 流式态同样应用 hasWebSearch 防闪烁）已采纳，需按 Round 2 final 摘要复核。|
|J3|technical|a49c438904bffa2bd40e25585d2334383c797393e72236141c0e56eb1b41d8f1|Technical Spec Reviewer|RESOLVED|Round 1 提出 5 项技术阻塞：(1) ErrInsufficientContent 文本不匹配 telemetry 匹配规则 -> 已改为 ssrf.go 类型化错误实现 TelemetryErrorClass() + errors.As + sanitizeErrorClassLabel；(2) mergeRetrievalOutcomes 丢失 WebDegraded 且未排除 "web" 桩 -> 已补齐合并与 src != "" && src != "tavily" && src != "web"；(3) unified.go 外层仍带 preferRecent && 且缺非批量 stage 回落 -> 已改为全场景方案 A 门禁、补齐 useTavilyBatch 守卫与非批量 stage 逐篇回落；(4) FetchBatch 缺 301 同站重定向匹配/PageCache 同 key/WithoutCancel/T4 IncludeRawContent 开关 -> 已全部补齐；(5) ChatMessageList 缺 T1 vs T2 raw_content 判定 -> 已增加 hasWebSource + hasWebSearch 确定性谓词。|
|J4|test|a49c438904bffa2bd40e25585d2334383c797393e72236141c0e56eb1b41d8f1|Test Spec Reviewer|RESOLVED|Round 1 提出 3 项测试阻塞与 1 项代码匹配提示：(1) S2/V2 补齐全部 6 项 FetchBatch 必测子场景（含规范化/301 匹配、零有效 empty_shell 不写缓存、全 SSRF 阻断、stable+recent 方案 A 与旧测试更新）；(2) V4 修正为 docker compose --env-file deploy/ecs-2g.env.example 并补齐 deploy 静态对齐断言；(3) S5/V5 补齐 deepSearch=undefined、流式态与 degraded/count:0 排除断言；(4) V3 补齐 telemetry 非白名单折叠与 webfetch 双侧断言。|
|J5|scope|b27c20a4c273a2c7c07daf73ba7841575851c0548f74f901f78a6d7e864716f2|Blind Scope Reader|PASS|Round 2 范围复核通过：全部 5 项修订均收紧既有 I1–I6 / AC1–AC6 / S1–S7 边界，无范围蔓延，严格对齐 U1–U5、R1–R9 与 B1（含 IncludeRawContent 开关与 4 MiB 重试、6 类 FetchBatch 子场景、类型化 ErrInsufficientContent、adapter 默认值 8 对齐及 hasWebSearch/pageCount 边界）。|
|J6|product|50b5fed570debc0c82138b130e565d1aa4f496ddc98b4c7e28b6f8ab2cbea343|Product Spec Reviewer|PASS|Round 2 产品复核通过：hasWebSearch 统一覆盖流式与完成态（消除 T1 闪烁且 T2 raw_content 准确标「已联网检索」），IncludeRawContent 仅对 T2/T3 开启并保护 192m 内存，方案 A 全场景覆盖 stable+recent 并支持 301 同站重定向匹配，非目标与只读/SSRF 红线完整保留。|
|J7|technical|50b5fed570debc0c82138b130e565d1aa4f496ddc98b4c7e28b6f8ab2cbea343|Technical Spec Reviewer|PASS|Round 2 技术评审通过：已补齐 ErrInsufficientContent 类型化 empty_shell 分类（零反向依赖）、mergeRetrievalOutcomes 合并 WebDegraded 与非 "web" 桩识别、方案 A 全场景门禁与非批量回落、FetchBatch 301 同站重定向/缓存键/T4 IncludeRawContent 隔离、前端 hasWebSearch 与 pageCount 契约，以及 XLH_SEARCH_MAX_RESULTS=8 构造默认值对齐；无剩余阻塞项。|
|J8|test|50b5fed570debc0c82138b130e565d1aa4f496ddc98b4c7e28b6f8ab2cbea343|Test Spec Reviewer|PASS|Round 2 测试复核通过：AC1–AC6 -> S1–S7 -> T1–T7 -> V1–V7 映射完整且确定性离线可执行（-race + httptest/stubs，零真实付费调用）；已补齐全部 FetchBatch 6 类子场景、typed ErrInsufficientContent 双包单测、可执行 docker compose --env-file 校验与静态默认值对齐、ChatMessageList deepSearch true/false/undefined 三态三阶段与 step.count 断言。|

# 评审记录

## 原始范围判断

首次读者隔离会话，仅收到按时间排列的用户逐字原话、原始核查现象及硬性限制，未读取仓库规格、调研或候选方案。下表保留脱敏后的原始判断摘要。

|B|输入摘要|读者|首次判断|
|---|---|---|---|
|B1|2cb310ed4260ba91dd225cca5deeb6c06bc8d0709724cad87c7e340092caf1b9|community_scope|最小结果聚焦线上展示与交互修复（375/390px 详情作者栏防重叠、打开长帖回顶与返回恢复滚动、卡片不露原始 Markdown、详情分隔线与外链可点、清晰展示转载来源）及后台内容管理页（待审/已发布状态隔离、查看待审与已发布帖、修改标题/摘要/话题/转载来源、一键发布或隐藏），上线时保持 125 篇存量帖原状不批量改动且不纳入三篇原创稿。必须保留线上 125 篇现状与社区可用性、三篇原创稿隔离、不自动推断转载许可、发布审批边界、只读助手与 Clean Architecture 约束、知识库与 AI 配额边界及权限隔离。无法仅凭原话直接推出对存量 125 篇自动清洗、三篇原创稿发布、重型 CMS/AI 自动审帖、整站视觉重构，以及 U4「按你说的」未明文指出的中文搜索改造与未来爬虫重写边界。未知项包括 U4 所指具体范围（是否含中文别名搜索与采集脚本修复）、待审与隐藏是否共用状态、摘要/话题/转载来源字段约束、原发时间与演示账号展示规则、分隔线具体目标和后台入口/鉴权/筛选细节。|

## 分阶段意见

|J|阶段|摘要|读者|结论|理由|
|---|---|---|---|---|---|
|J1|research|33150dcba18d4d53ae8182c9df7632dbf7ca92d5caf18cfbefcb3eb7e38808c7|community_research|RESOLVED|首审 BLOCK（3 项阻塞 + 3 项次要）。B1：评测 `SourceRef` 实为顺位键 `idx+1` 且存量 125 篇未回填 `source_ref`，已修订 R3/R4/R9 与方案 1，明确提取稳定原评直链/哈希降级及存量兜底边界。B2：`CleanMarkup` 尚未处理 `[p]`/`[br]`/`[carousel]`/`[url="..."]` 且 `client_test.go` 仅测带 `\n` mock，已新增 R40 并修订 R6/R7 与方案 2。B3：`store.go#L380-L403` `ListReplies` 未校验母帖 `status='published'` 存在隐藏帖评论泄漏，R36 误称 `UpdatePost` 清画像缓存，且 `hidden->published` 缺向量入队，已新增 R41–R43 并修订 R15/R22/R36 与方案 5。次要项已补齐 R16 评论审核与 `channels?view=manage`、R11 索引口径、R24/R25 详情内切频道/话题归零边界，并清理 R 表边界列。新版本交同一读者复审。|
|J2|research|c89b193e50535da2a869189c8fb5a214469572ed4aab2d84bcd358dae29df119|community_research|RESOLVED|原版 PASS，因 `make hooks` 中 `check-doc-links.sh` 将反引号内 Markdown 链接占位示例误判为相对断链，仅将 `research.md` 两处示例改为 `https://...` 后另审。|
|J3|scope|66c0ac2506a8a0fb5434f5a9797be0456d6312aab61505946e6370f102722ea2|community_scope|RESOLVED|首审 BLOCK（3 项阻塞 + 3 项次要）。阻塞 1–3：从 `I4` 移除超出 U6 范围的「纯文本正文修正」「集成既有置顶/精华状态」「`review_note` 待审备注字段」，连同「后台改频道」一并移入 `I9` 明确排除。次要 M1–M3：`I5` 补全 `CleanMarkup` 共用路径（R7/R40）、Clean Architecture 边界与既有置顶/精华/评论审核接口（R15/R16）；`I7` 统一结构化 `source_url` 仅限 `https://`、正文外链限 `http:`/`https:`；`I8` 移除误引的 R43；`I3` 补全 U3 与 R 引用并明确 `source_ref` 仅作导入内部去重键；`I4` 与范围说明明确原发日期为可空子字段；`I6` 明确仅管理员单帖操作且 `enqueuer != nil` 时触发向量入队。新版本交同一读者复审。|
|J4|scope|2e62d58eea87e99eb54c98b38dabccf73be42dadff278152fe2d7e9d9f40436b|community_scope|RESOLVED|原版 PASS，因 `research.md` 修复两处 Markdown 链接示例格式触发 `research`/`scope` 摘要更新，范围表未变，交同一读者确认新摘要。|
|J5|product|b8d45bea2e70218b145decafd10f49da991805753fb0f2ebd56dd52af2c7e6ec|community_scope|RESOLVED|首审 BLOCK（4 项阻塞 + 2 项次要）。P1：`initialPost` 返回未重置 `scrollTop = 0` 且恢复焦点未设 `preventScroll: true`，已修订 `plan.md` AC1、`spec.md` S2 与 `V8`。P2：后台待审帖需查看完整只读正文且清单需 `#ID` 精确查找，已修订 `spec.md`、`plan.md` AC5/AC6 与 `V2`/`V9`。P3：补齐 `/admin/posts` 单状态移除提示、快捷切换与编辑面板同步、未保存切帖确认、`repost->original->repost` 内存草稿、0 条空态与失败重试。P4：`plan.md` AC3 补齐默认 `sort=recommend` 主命中优先分级。次要 M1/M2 已补窄屏转载署名栏校验并统一文案「游戏方公告」。新版本交复审。|
|J6|technical|b8d45bea2e70218b145decafd10f49da991805753fb0f2ebd56dd52af2c7e6ec|community_research|RESOLVED|首审 BLOCK（2 项阻塞 + 4 项建议）。TB1：`plan.md` AC3 补齐 `recommend.go` 三路召回 SQL 主命中优先与 `RankAndRerank` 分层重排（防 `DiversityWindow` 插队），明确 `store.go` `useCursor` 条件并拆分 `TestServiceListPosts` 键集/偏移用例。TB2：`CleanMarkup` 区分纯媒体删内容与 `[expand]`/`[carousel]` 仅去壳保正文，单字母 `[b]`/`[i]`/`[u]`/`[s]`/`[p]` 严格要求成对闭合，属性仅允 `=值` 或 `key=value`，保护 `[W][A][S][D]`/`[I]`/`[P]`/`[i want a refund]`。另收口 `009` `lock_timeout` 与 6 条独立约束块、`SafeMarkdown` 行内代码优先与 ASCII 裸 URL 正则、`changedViewer`/删帖/编辑同步、`sourcePublishedAt` 空串归一及并发 `23505` 归跳过。新版本交复审。|
|J7|test|b8d45bea2e70218b145decafd10f49da991805753fb0f2ebd56dd52af2c7e6ec|community_test|RESOLVED|首审 BLOCK（5 项阻塞 + 2 项次要）。BLOCK-1：`T6`/`V10` 收束为本地确定性全仓门禁（补 `make eval`、`make postgres-static` 与 `assistant/agent/eino` 竞态），远端 PR Actions 归入 PR 交接外部检查解开时序死锁。BLOCK-2：PG 集成命令补 fail-fast `test -n`、`--- SKIP:`=0、独立临时库与修正包路径。BLOCK-3：`V4` 补高热精华偶提强反例、带 `embedding`+用户事件覆盖三路召回、真实 PG `ForumAdapter` 与 `>=3` 页翻页。BLOCK-4：`V1`/`V2`/`V3`/`V5` 补齐真实 PG 管理读写、旧列写入兼容、多空 `source_ref` 共存、并发竞争、4 条 `CleanMarkup` 复用路径、非法 `--status` 退出码 2 与 `ListReplies` 仓储+HTTP 三类反例。BLOCK-5：`V6`–`V9` 严格区分模拟接口与隔离实联浏览器（标明模拟移动视口非真机），补 `.page-stage.scrollTop` 实测、双真实入口、断点两侧宽度记录、键盘与竞态及无 `I9` 控件断言。次要 MINOR-1/2 已补 `V11` 回退锚点/校验和/`/readyz`/401+`no-store` 及排除项复测条件。新版本交复审。|
|J8|product|ff10a84d6bebe08e2cd7e5a433f3c8fe9c6c0a94af885f441299f343ee750dec|community_scope|RESOLVED|原版 PASS，因 `make hooks` 修正 `research.md` 与 `plan.md` 四处 Markdown 链接占位示例为 `https://...` 触发新 `final` 摘要，另审确认。|
|J9|technical|ff10a84d6bebe08e2cd7e5a433f3c8fe9c6c0a94af885f441299f343ee750dec|community_research|RESOLVED|原版 PASS，因 `make hooks` 修正 `research.md` 与 `plan.md` 四处示例文本为 `https://...` 触发新 `final` 摘要，另审确认。|
|J10|test|ff10a84d6bebe08e2cd7e5a433f3c8fe9c6c0a94af885f441299f343ee750dec|community_test|RESOLVED|原版 PASS，因 `make hooks` 修正 `research.md` 与 `plan.md` 四处示例文本为 `https://...` 触发新 `final` 摘要，另审确认。|
|J11|research|8a4bf9eaa5db605ee04fdebab9c47e3ad011768082bc9335b23ceddeb8594893|community_research|PASS|只读复核确认 `research.md` 仅 L47 与 L90 修改 Markdown 链接占位示例为 `https://...`，调研结论、源码定位与反例均无实质变化。仅做只读复核。|
|J12|scope|e07f2c32c1fea90f503438f038af4a433ff502e894c21cbe0865b98467a2de72|community_scope|PASS|只读复核确认 `spec.md` 范围表 `I1`–`I9` 无任何改动，`research.md` 仅修改两处链接占位示例，范围判定维持通过。仅做只读复核。|
|J13|product|7bc95f9ee95d34e8a129b8dade8cf2404c5ccfff9bd5c82e690f5d90263892af|community_scope|PASS|只读复核确认仅 `research.md` 与 `plan.md` 四处链接占位示例微调，产品交互、失败恢复、`I8`/`I9` 红线与全部用户旅程维持通过。仅做只读复核。|
|J14|technical|7bc95f9ee95d34e8a129b8dade8cf2404c5ccfff9bd5c82e690f5d90263892af|community_research|PASS|只读复核确认仅四处文档占位示例调整，`spec.md`/`tasks.md`/`test-plan.md` 零改动，技术契约、迁移回退与架构边界维持通过。仅做只读复核。|
|J15|test|7bc95f9ee95d34e8a129b8dade8cf2404c5ccfff9bd5c82e690f5d90263892af|community_test|PASS|只读复核确认仅四处文档占位示例调整以通过断链钩子检查，`spec.md`/`tasks.md`/`test-plan.md` 零改动，测试计划与可证伪性维持通过。仅做只读复核。|

三方各自复核同一版本的全套规格文档（`final` 摘要 `7bc95f9ee95d34e8a129b8dade8cf2404c5ccfff9bd5c82e690f5d90263892af`），当前已完成草案评审与用户开发批准。合并、生产部署与线上存量帖处置仍需用户另行明确授权。

- Approval: 7bc95f9ee95d34e8a129b8dade8cf2404c5ccfff9bd5c82e690f5d90263892af 2026-12-29 用户在完整方案交审后明确回复「pizhun」（批准）。授权 T1–T6 的代码实施、隔离库与多视口浏览器验证及提交 PR。合并、生产部署及线上 125 篇存量帖处置不在本次授权内。

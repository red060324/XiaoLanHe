# 评审记录

## 原始范围判断

|B|输入摘要|读者|首次判断|
|---|---|---|---|
|B1|1a429273172e956ed5899246e29e1d7d8d8a236fc5b12d137705099b7eea5a06|Blind Scope Reader (`6afbd872-4f47-4b5a-bbe3-f4b235c006f7`)|最小必要范围仅包含两条解耦、零 Schema 变更、零 HTTP 契约改动的一次性 CLI 链路：① 扩展 `internal/ingestion/steam` 抓取 Steam 中文高赞评测与官方公告，提供 `cmd/ingest-community` 支持本地导出 JSON + ECS 容器幂等导入（非管理员不可登录演示账号、按 `(game_id, title)` 去重）填充 45 个游戏板块约 80–120 篇帖子；② 沉淀 20–24 题全链路黄金评测集与 `cmd/eval-live` 复用 `admineval.Service` 幂等种子化并按 `<=10`/`deepSearch<=3` 分批执行真模型与可选 Judge 评测落库；③ `Dockerfile` 并列编译两 CLI。严禁本次改动线上 AI 助手业务代码（须先产出基线诊断报告再另开优化变更），严禁绕过鉴权或将大抓取 JSON 提交进 Git，且上线执行必须先导入社区帖再跑评测基线。|

## 分阶段意见

|J|阶段|摘要|读者|结论|理由|
|---|---|---|---|---|---|
|J1|scope|b8d79de9ce94d019109b133fb5e521e42ead3c43bd31d55d4e476a729c63f37e|Blind Scope Reader (`6afbd872-4f47-4b5a-bbe3-f4b235c006f7`)|RESOLVED|Round 1 范围通过，后续因补齐 3 项向后兼容 JSONB 评测断言更新范围并由 `J5` 复核通过。|
|J2|product|a7dabf265f566db53485113a0fec28b5b7ee147686a1b08a117ce3bcba68aee3|Product Spec Reviewer (`54437865-46d5-4042-ab70-70d31ba5d4d9`)|RESOLVED|Round 1 指出 3 处产品断言失真（SSRF/空壳遇错判失败、零幻觉空期望恒返 1.0、`expectedSkill` 缺失及 12 题缺 `SourceForum` 评价与只读拒绝）与公告标注/`ValidateAndNormalizeCase`；已在 Round 2 全部修复并经 `J6` 复核通过。|
|J3|technical|a7dabf265f566db53485113a0fec28b5b7ee147686a1b08a117ce3bcba68aee3|Technical Spec Reviewer (`55fed171-f6ad-4ece-a092-e3aff451633b`)|RESOLVED|Round 1 指出 3 处技术与运行风险（`admineval` 断言失配、`180s` 整批超时、`EnsureDemoUser` `LOWER(user_name)`/`ListPosts` 游标分页/`MaxOpen=4`/生产同构装配与 `ErrConflict` 种子化）；已在 Round 2 全部修复并经 `J7` 复核通过。|
|J4|test|a7dabf265f566db53485113a0fec28b5b7ee147686a1b08a117ce3bcba68aee3|Test Spec Reviewer (`862c5e98-4eea-41c3-87ef-7da20de88704`)|RESOLVED|Round 1 指出 4 项测试规格缺陷（`V2` PG17 实库命令与 `0 SKIP`/往返、`ValidateAndNormalizeCase` 与负向断言、`V5` 四二进制构建、`V4` `deepSearch>=4` 合成拆批与 `--case-type`）；已在 Round 2 全部修复并经 `J8` 复核通过。|
|J5|scope|6cb06e2e45315f8fe92809f30fc5c911ac9565a316cebe775d0cccdc8a3c12bd|Blind Scope Reader (`6afbd872-4f47-4b5a-bbe3-f4b235c006f7`)|PASS|Round 2 仅在现有 `expected_json` JSONB 内向后兼容增补 `expectedSkill`/`expectedErrorClass`/`expectNoDelta` 并补充 `LOWER(user_name)`、游标分页、`MaxOpen=4` 与 `BatchOverallTimeout=600s` 加固；零 Schema 迁移、零 HTTP 破坏、零 AI 链路业务代码改动，未突破 `B1` 最小范围。|
|J6|product|15077cb81e0297608cdefcc831a075b39c5ab587ff2f455c317bc8b447edb9d1|Product Spec Reviewer (`54437865-46d5-4042-ab70-70d31ba5d4d9`)|PASS|Round 1 全部 3 项阻断与 2 项润色建议均已闭环：通过现有 JSONB 向后兼容补齐 `expectedSkill`/`expectedErrorClass`/`expectNoDelta` 使护栏/SSRF/空壳/零幻觉可证伪；12 题 `assistant_e2e` 补齐 `SourceForum` 社区评价与只读拒绝并保持 12/4/4/4=24 配比；公告中文前缀/来源标注及 `ValidateAndNormalizeCase` 已对齐。|
|J7|technical|15077cb81e0297608cdefcc831a075b39c5ab587ff2f455c317bc8b447edb9d1|Technical Spec Reviewer (`55fed171-f6ad-4ece-a092-e3aff451633b`)|PASS|Round 1 全部 3 项技术阻断闭环：契约命名与可选 JSONB 断言对齐、`cmd/eval-live` 配置 `BatchOverallTimeout=600s`/独立拆小批/`MaxOpen=4`/生产同构 `UnifiedAssistant` 装配与 `ErrConflict` 幂等种子化、`EnsureDemoUser` `LOWER(user_name)` 防碰撞与 `ListPosts` 游标分页去重，满足 Clean Architecture 与 5 容器/`mem_limit` 约束。|
|J8|test|15077cb81e0297608cdefcc831a075b39c5ab587ff2f455c317bc8b447edb9d1|Test Spec Reviewer (`862c5e98-4eea-41c3-87ef-7da20de88704`)|PASS|Round 1 全部 4 项阻断与 `V6` 顺序前置闭环：`V2` 补充 PG17 实库必跑命令/`0 SKIP` 硬约束与 `--export`/`--import -` 往返；`V3` 补齐 3 项可选 JSONB 正反例单测；`V4` 补齐 `deepSearch>=4` 合成拆批与 `--case-type`；`V5` 补齐四二进制 Linux 交叉编译与 Compose 零改动；`V6` 明确先导入社区确认非空再跑黄金基线。|

- Approval: 15077cb81e0297608cdefcc831a075b39c5ab587ff2f455c317bc8b447edb9d1 user 2026-12-23 批准

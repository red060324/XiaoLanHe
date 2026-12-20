# 从原始要求到交付证据

在 [主流程](../../skills/plugins/xiaolanhe/skills/xiaolanhe-feature-workflow/SKILL.md) 中运行 `make agent-check`。仅看 GitHub 时按同一版本的链接人工核对。旧格式保留历史记录。新建规格从 [spec 模板](spec-template.md) 开始，目录名为八位日期加短横线和功能名，模板示例必须替换。Base 取 `git merge-base HEAD origin/master` 的完整 SHA。所有命令在仓库根目录运行，可用 `CHANGE=目录名` 指定对象。默认根据分支和变更选择唯一活动规格。

## 选取工作量

|风险|交稿前材料|独立判断|
|---|---|---|
|Fast|沿用生命周期中的无业务影响小改，写明范围、验证与交接。生产路径内的小改用最小 Lite|作者自检|
|LITE normal|spec.md 内联 [调查](research-template.md)，[tasks.md](task-template.md) 和 [test-plan.md](test-plan-template.md)|写反例及核验结果|
|LITE elevated|另加 [review.md](review-template.md)|先盲审，再综合复核产品、技术、测试|
|FULL normal|独立 research.md、review.md 和 [plan.md](plan-template.md)|先盲审，复核三个角色|
|FULL high|同 Full，数据迁移、发布安全、架构变动按此处理|增加独立调查复核，优先并行审方案|

产品目标、范围或技术决策变动需重新交用户确认。按 [审批流程](../guidance/development-lifecycle.md) 提交材料后暂停。用户确认后在 review.md 记录实际确认。执行状态和结果放在 [report.md](report-template.md)，避免更新进度改变验收口径。

## 调研和盲审

1. 按 [调研指引](../../skills/plugins/xiaolanhe/skills/xiaolanhe-research/SKILL.md) 保留按时间排列的 U 原话，列明 R 证据。git 用相对路径加 #L起始行-L结束行，file 用 evidence/ 下的脱敏文本，url 用 HTTPS 固定提交路径或 #version=版本标识。单文件上限 1 MiB。脚本只核对格式、Git 对象及本地可读性，网页真实性要另行验证。
2. `make research-check` 返回 input 和 research 摘要。高风险将独立调查结果记为 J 行，阶段 research，运行 `make spec-review-check STAGE=research`。依据变化须重新核对。
3. 依照 [两轮评审](../../skills/plugins/xiaolanhe/skills/xiaolanhe-spec-review/SKILL.md) 给独立读者原话，保存 B1、input 摘要和首次判断。随后对照 I 表。USER 引 U，EXISTING 引 R，REQUIRED 引前面可交付的 I 并说明删除后果，PROPOSAL 须另引明确确认该提议的 U 编号才能交付。未确认的提议与 UNKNOWN 均不进入 AC。不适用的确认列填减号。
4. `make spec-scope-check` 输出 scope 摘要。同一读者写 scope 意见，运行 `make spec-review-check STAGE=scope`。该阶段只需原始材料和范围表。任何新原话都需要新的独立判断。

## 正式方案

表头按模板使用，编号由列前缀和正整数组成，引用之间用空格。每行首尾保留竖线，字段内用全角竖线。每个验收 AC 指向可交付的 I，每个场景 S 引 AC，每个 V 引 S，每个任务 T 引相同阶段的 V 及对应 AC。阶段有 PRE_MERGE、ROLLOUT、FOLLOW_UP。后续工作不能独自承担当前交付。Full 的计划逐项标出 AC 编号并按 [设计要求](../guidance/spec-driven-development.md) 展开。

- `make spec-diff` 输出范围、方案摘要 final、验收和相对基线的文件清单。读者逐项比较行为，排查合法编号下暗加需求的情况。摘要不能认证身份或语义。
- `make spec-check` 检查结构。DRAFT 和 BLOCKED 允许记录缺评警告。`make spec-review-check STAGE=final` 严格检查。J 表记录阶段 scope、research、product、technical、test，后三者用 final 摘要。结论为 BLOCK、RESOLVED 或 PASS。保留历史意见，解决后记录依据并重新复核。原文修订重做输入及后续，改动计划或断言影响 final，补录报告不影响方案。
- 获批后单独写入 `- Approval: 完整final摘要 实际确认出处及范围`。状态可以更新。历史批准另作普通段落保存。脚本只核验记录对应的版本，不颁发审批。
- 按 [测试指引](../../skills/plugins/xiaolanhe/skills/xiaolanhe-testing/SKILL.md) 在报告中填写每个 T 和 V 的 E 行。更新同一行并在正文保留运行历史。READY 要求 PRE_MERGE 任务 DONE、断言 PASS，数量为正且有证据。COMPLETE 还需 ROLLOUT 证据。零执行、失败、跳过、受阻均须如实记录。

## 本地、PR 和归档

事件 Hook 只提醒。Git pre-commit 按整份暂存区检查。make spec-drift 读基线至工作区的完整差异，PR 用 GitHub 源分支，分离 HEAD 可显式提供 CHANGE。业务路径必须有对应获批规格。合并后的主干按事件基线验证规格内容，避免把 master 误作开发分支。纯文档无需追补旧报告。make workflow-test 在临时库演练。以上离线检查接入已有 make pr-check。

`make spec-archive CHANGE=目录名` 预览已完成规格。复核 expect 后运行 `make spec-archive CHANGE=目录名 APPLY=1 EXPECT=完整摘要`，在原目录原子写入 .spec-receipt.json。文件和证据发生变化时重新预览。已有回执不同则停止，保留原始记录并通过评审记录更正。检查不会推送或发布。上线后的证据需经单独文档变更记录，合并仍遵循原审批与 ECS 流程。

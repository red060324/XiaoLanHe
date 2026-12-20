# 为什么文件齐全仍会交付错误需求

基线为 XiaoLanHe a5f9627dacc589ac0412ff05e92b92747207e772。对照项目为 KiraStream f9058969263e9a85cb1bbae2f01337fc578a8114。调查日 2026-12-20。以下聊天摘录只记录影响决策的原话，仓库读者不能凭此推断审批状态。

## 原始输入

|来源|用户原话或上下文|限制|
|---|---|---|
|U1|“额我觉得没必要针对客户端特别写吧？我们就做通用的就ok”|GitHub 仓库自足，无需特定客户端|
|U2|“额没事，确实是提醒，但是我要求的agent读了这个之后确定需求了就写spec这个流程现在是对的吗”|提醒和实施前的人审分开|
|U3|“你参考下…这里聊的关于spec的”及“那你先来第一阶段”|上一轮第一阶段包含模板、专项 Skill、盲审、检查、失效和归档及正反验证。社区 V3 重审属于第二阶段|
|U4|“这里就直接改成输入话题名不就行了吗，还要#干啥”|仅用作反例。不能把参考截图的井号要求覆盖到用户后续纠正上|

## 可复核证据

|编号|定位与方法|结果及证据边界|
|---|---|---|
|R1|[提醒脚本](../../.agents/scripts/spec_reminder.py) 第 84–138 行及 [开发规范](../../docs/guidance/spec-driven-development.md)|按分支和文件非空判断下一步，无法判断需求来源、复核人或测试执行情况。保留现有分支识别和人工授权。|
|R2|[漂移检查](../../.hooks/check-spec-drift.sh) 在仓库根目录执行下方对照|生产路径单独输入返回 1，附加并不存在的无关文档路径返回 0。脚本只接收文件名。这个实验说明路径规则的边界，不能证明有人曾冒用批准。|
|R3|[统一流程任务](../20261218-unify-agent-workflow/tasks.md) T4 和 [报告](../20261218-unify-agent-workflow/report.md)，对照 git log -1 78476d3|合入后报告仍为草稿。可复核的是状态差异，无法由合并事实推断所有测试已经通过。|
|R4|[KiraStream 范围审查](https://github.com/red060324/kirastream/blob/f9058969263e9a85cb1bbae2f01337fc578a8114/.agents/skills/kirastream-spec-review/references/scope-review.md) 和 [范围测试](https://github.com/red060324/kirastream/blob/f9058969263e9a85cb1bbae2f01337fc578a8114/.agents/scripts/test_scope.py)|本机在该版本执行 python3 -B .agents/scripts/test_scope.py，10 项通过。证明参考项目能检查部分越界引用，不能证明小蓝盒已经具备该能力。|
|R5|[KiraStream 评审脚本](https://github.com/red060324/kirastream/blob/f9058969263e9a85cb1bbae2f01337fc578a8114/.agents/scripts/spec_review.py) 与 [流程入口](https://github.com/red060324/kirastream/blob/f9058969263e9a85cb1bbae2f01337fc578a8114/.agents/scripts/spec_flow.py)|基线文件与行号、评审摘要、归档预览可复用设计。其三态流程与小蓝盒的 VERIFYING、BLOCKED、ROLLOUT 等状态不兼容。|
|R6|社区分支 a5caff8 的 specs/20261218-community-v3/test-plan.md V3 与 report.md 风险段|旧镜像回退列入已完成项，报告却明确未实测。应区分每项必测断言，不根据整组状态推断。只作样例，不要求合并该分支。|

```sh
bash .hooks/check-spec-drift.sh internal/community/example.go
bash .hooks/check-spec-drift.sh internal/community/example.go docs/unrelated.md
```

## 取舍

仅增加模板无法发现 R2 和 R6。直接移植外部脚本会改变状态机、分支名称和发布假设。选择移植判断规则和反例，用本仓库现有 Python、Make、Git 和人审入口实现。自动检查能发现错误引用，无法判定引用是否支持主张。把“强制输入 #”挂在合法编号下的同义改写必须让独立读者识别。无可靠证据时保留未知，不能把补充功能当作解决方案。

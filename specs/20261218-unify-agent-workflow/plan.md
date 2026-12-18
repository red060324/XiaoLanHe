# 技术方案

## 流程职责

| 改动 | 维护位置 | 目标 |
|---|---|---|
| 分支及合并规则 | skills/plugins/xiaolanhe/skills/xiaolanhe-feature-workflow、AGENTS.md、生命周期文档 | AC1 |
| 统一检测 | .agents/scripts/spec_reminder.py，Python 3 标准库 | AC2、AC3、AC4 |
| 客户端接入 | .agents/hooks.json 和 .codex/hooks.json | AC2、AC4 |
| 同步与排查 | sync_repo_skills.py、docs/reference/ai-coding-harness.md、独立离线测试 | AC1、AC5 |

先从最新主干切 codex/<feature>，允许在此分支准备规格。Lite 需要 spec.md、tasks.md、test-plan.md。Full 增加 plan.md，交付补 report.md。状态与分支字段固定写入模板。Agent 在用户明确同意范围、方案和测试后记录批准，再实现。脚本仅检查文件与状态，不验证人的身份，不自动审批。保留合并与生产操作的人为授权，合并会触发部署，应在授权时一并说明。

## 一个检查器与两个协议

入口通过固定参数选择客户端，不从用户输入拼命令。反重力沿用现有脚本路径，改为执行独立 Python 文件，stdin 留给客户端 JSON。返回 injectSteps[].systemMessage.systemMessage。Codex 通过受信项目 .codex/hooks.json 的 UserPromptSubmit，返回 hookSpecificOutput.hookEventName=UserPromptSubmit 与 additionalContext。命令按目标仓库根解析，处理路径空格，不从任意当前目录加载同名脚本。保留手工检查模式，便于在外部线程明确切到项目后运行。不要注册重复的全局或插件 Hook。

一次读入有界 JSON，忽略 prompt，不回显原始输入。非目标事件或无提醒均返回 {}、退出 0，不输出拒绝指令。Git 只读、本地、不触发 fetch，子进程总预算小于客户端 5 秒超时，不重试。使用脚本位置和 git rev-parse 核对目标根。禁止跨仓库读取和跟随逃逸符号链接。无持久化、日志或外部服务。

## 检查顺序

1. 主干或 detached HEAD 给出先建分支提示。其他分支取 origin/master 的 merge-base；未找到提示手工核对，不推定规格已齐。
2. 合并基线差异与 git ls-files --others --exclude-standard 的逐文件路径，使用 NUL 分隔。按 specs/YYYYMMDD-name/ 分组，忽略删除项。校验分支匹配、非空文件、Lite 或 Full 和状态，允许当前社区 v3 合并行元数据及原有英文模板。历史未标注的规格提示人工核实。
3. 无匹配说明应补规格，缺件点名文件，DRAFT 提醒待审，BLOCKED 提醒核对阻塞。多个匹配或未知状态需核实。APPROVED、IMPLEMENTING、VERIFYING、READY、ROLLOUT、COMPLETE 在文件完整时静默。该提醒不改变阶段权限。
4. 保护用户配置。Skill 同步先预览差异与目标，已有未合并本地改动不替换，独立目录测试两次同步。不更改 core.hooksPath。仓库 pre-commit 配置已有企业转调路径，先检测命令可用性；未安装时明确报告，列出手动 Make 检查，避免宣称等价自动执行。

## 激活和回退

在以仓库为工作区的新会话验证。Codex 按官方要求检查项目和命令信任，需用户审核时不代替用户授信。反重力核查实际首轮事件。仅以脱敏用例结果记录分支、期望、实测和版本。回退通过 PR 撤销本次项目配置、脚本及文档，恢复已备份的本地 Skill 版本。无业务表或服务配置迁移。即使仅改文档和脚本，合并仍可能触发现有部署，合并前核实。

参考 [Codex Hooks](https://developers.openai.com/codex/hooks/) 和仓库 PR #9。

## 通用入口（AC6–AC8）

README → AGENTS.md → 现有 Skill 正文。工作区技能目录用相对链接指向同一正文，纯链接阅读和禁用符号链接的平台直接访问正文路径。Makefile 和现有事件适配器共用同一状态机。手动命令对不可判定状态返回非零退出码，事件接口仍静默。任何状态都不授予写入权限。保持现有 CI 与 Git 配置。

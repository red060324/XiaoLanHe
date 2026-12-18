# 双客户端工作流验收记录

分支 codex/unify-agent-workflow，基线 39d3942。维护人 Red。2026-12-18 已批准规格和实施。范围见 [需求](spec.md)、[方案](plan.md)、[执行任务](tasks.md)及[测试计划](test-plan.md)。[草稿 PR #14](https://github.com/red060324/XiaoLanHe/pull/14)，实现提交 161f745。

## 变更与验证

| 要求 | 变更 | 证据 |
|---|---|---|
| AC1 | 仓库 Skill、AGENTS、生命周期、模板和同步器 | 隔离安装与重复同步一致，冲突及旧锁下的本地修改保留。本机旧版仅预演，未覆盖 |
| AC2–AC3 | 共享检测器、两个项目事件入口 | 原版首轮之后仍提醒的回归用例先失败后通过。主干、缺件、草案、批准、阻塞、不明、多份、错误分支、缺基线、非项目、未跟踪至提交、子目录均有断言 |
| AC4 | 只读 Git、输入大小、超时、事件限定 | timeout、符号链接、畸形事件与合成敏感字符串检查通过。未改部署、Git 全局设置或 CI |
| AC5 | harness 诊断与回退说明 | BLOCKED 时提示核对阻塞原因。真实客户端激活留待 V7，项目外会话不能证明已激活 |
| AC6–AC8 | README、AGENTS、同源技能入口、通用命令与架构说明 | 空 HOME 的独立副本通过 V8 |

## 通用入口复验

首次发现性测试因 README 缺少入口失败。补齐后 Python 11/11 通过。用本地 clone 和暂存快照、空 HOME、禁用全局及系统 Git 配置验证 README 和 AGENTS 指向同一技能，目录链接解析到同一文件。未调用客户端 Hook。当前分支返回 RESOLVE_BLOCKER，临时分支从 CREATE_SPEC 到 REVIEW_SPEC，再到 IMPLEMENT。后两项使用隔离的模拟规格。make hooks architecture spec-drift 通过。此次仅复测流程相关变更，未重跑下方完整应用检查。

## 前一轮执行结果

- Python 3.9，运行 `python3 .agents/tests/test_workflow.py -v`，9/9 通过（18.1 秒）。模拟使用配置中实际命令，不发送真实提示词。
- `git diff --cached --check`、`make hooks architecture spec-drift` 通过。临时环境 pre-commit 4.3.0 运行四项通过，暂存文件没有占位符检查适用的文件类型，故该项跳过。常规终端未安装全局 pre-commit，不宣称自动覆盖其他终端。
- `make verify` 初次受本机编译缓存权限限制，获准重试后 Go vet、普通单测、评测与前端 107 项通过。已有 macOS LightRAG 目录权限断言失败，实际 02750，期望 0750。未修改 deploy。单独 `make web-build` 通过，入口 293838 / 512000 字节。
- 现有 Linux 镜像在默认组 0 下不满足两项测试前提。以普通用户组 1000 重跑同一组四个 unittest 模块，190/190 通过。未跳过原有权限断言。
- 本机 make ci BASE_REF=origin/master 已执行，Go 普通及竞态测试通过，前端 107 项通过，最终同样在上述 macOS 断言失败。GitHub CI 工作流为 disabled_manually，PR 未产生检查记录。未改变工作流开关。临时夹具只在隔离测试目录内生成。无业务 API、数据库、外部模型或产品运行时变更。

- 实现提交时用临时环境 PATH 实测 Git 的 pre-commit 转调，四项通过，一项无匹配文件。没有安装全局工具或替换 Git Hook。
- Codex CLI 0.147.0 的 hooks/list 在独立副本返回零配置错误，未列出项目 Hook。需在受信项目中按客户端策略审核。Antigravity 仅验证事件协议。两端均未声称生产激活。

## 就绪与风险

T4 和 V6 因上述验证差异未完成，PR 保持草稿。维护者需复核本地平台差异及远端检查。项目 Hook 仅在受信客户端工作区生效。手工测试和激活说明见 [harness](../../docs/reference/ai-coding-harness.md)。回退通过 PR 撤销本变更，保留原本地配置。合并会触发部署，须事先取得授权。

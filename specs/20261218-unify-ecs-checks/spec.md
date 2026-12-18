# 统一 PR 检查与杭州 ECS 部署

- Status: VERIFYING
- Branch: codex/unify-ecs-checks
- Mode: FULL
- Owner: XiaoLanHe 维护者
- Source: 用户同意保留一个工作流，整合轻量检查，重型集成测试按需运行。

## 目标和现状

保留 Build & Deploy XiaoLanHe to Hangzhou ECS。现有 deploy-ecs.yml 可复用镜像发布、部署串行控制和健康检查。已停用的 go.yml 依赖真实中间件，删除前须保留本地验证入口。现有 Makefile 提供独立检查目标。仓库是否强制合并前通过检查由分支规则决定，本次不改设置。

## 范围与验收

- AC1 仓库只保留 deploy-ecs.yml。所有针对 master 的 PR 都运行轻量检查，包括文档和工作流改动。PR 不推送镜像、不访问部署凭据、不连接 ECS。
- AC2 格式、静态分析、仓库 Hook、架构、Spec 漂移、Go 测试和前端单测均需成功。缺基线或检查失败应报告失败。沿用现有 Spec 提醒规则，不增加审批拦截。
- AC3 推送到 master 和手动选择 master 时先验证再发布。失败不发布。其他分支手动运行不能发布。保留现有镜像标签、部署目标及健康探测。
- AC4 重型中间件集成测试保留本地按需执行说明。常规远端检查无需真实中间件或模型凭据。同步开发与验证文档。
- AC5 PR 之间及 PR 与部署之间互不取消。主干部署保持串行。

不修改应用、数据库、服务器、分支保护和密钥。不执行额外生产演练。合并另行获批。

参见[技术方案](plan.md)、[任务](tasks.md)和[测试计划](test-plan.md)。

用户在评审草案后回复“ok”，批准实施。合并和部署另行确认。

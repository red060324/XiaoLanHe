# 技术方案

| 改动 | 归属 | 验收 |
|---|---|---|
| 删除 go.yml，保留 deploy-ecs.yml 名称与路径 | GitHub Actions | AC1 |
| 抽取可本地复现的轻量 Make 目标 | Makefile、检查作业 | AC2、AC4 |
| 限制构建和部署的事件、引用及依赖 | 发布作业 | AC1、AC3 |
| 更新验证命令和适用范围 | 开发文档 | AC4 |
| 按 PR 编号隔离并发组，保留主干部署组 | 工作流 | AC5 |

## 检查作业

使用 pull_request 事件，令牌仅读取仓库内容。完整检出历史，安装 go.mod 对应 Go、Node 22、ripgrep 和前端锁文件依赖。PR 使用基线提交，主干 push 使用推送前提交，手动主干部署使用当前提交的父提交。验证基线存在且可比较，避免脚本静默回退。通过 BASE_REF 传入。

轻量目标组合 fmt-check、vet、hooks、architecture、spec-drift、test 和 web-test。保留 make ci、make verify 和 make integration-live 作为独立本地选项。核对 Hook 脚本退出码和所需工具，按真实依赖更新文档。现有 spec-drift 接受规格或长期文档证据，不能证明人工批准。

## 发布边界与回退

仅当事件是 push 或 workflow_dispatch、引用为 refs/heads/master 且验证成功时允许 build-and-push。deploy-ecs 依赖成功的构建，使用当前 SHA 镜像。仅发布作业引用部署密钥。不要在 PR 上使用 pull_request_target。PR 使用独立并发组，部署组不取消执行中的发布。

失败时检查作业日志和当前运行版本。若部署后健康探测失败，报告最近健康版本并征得授权再恢复。流程变更通过回退 PR 撤销，保留旧 CI 的停用状态。不得因测试失败自动部署或重试生产写入。

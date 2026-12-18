# 交付记录

## 变更与验证

| 验收 | 实现 | 证据 |
|---|---|---|
| AC1、AC3 | 仅保留 deploy-ecs.yml，verify 使用只读权限，主干发布依赖检查成功 | TestWorkflowSeparatesChecksFromRelease 在旧版双工作流失败，合并配置后通过。发布仍使用 SHA 镜像和原有健康探测 |
| AC2 | make pr-check 校验基线并组合七项检查 | 本地 Go 54 个有测试的包、Vitest 107/107 通过。隔离副本分别拒绝缺基线、无文档业务改动和失败单测，补文档后 spec-drift 通过 |
| AC4 | 更新 README、AGENTS、流程和验证指南。原来依赖 go.yml 的启动校验和诊断迁至 deploy/check-lightrag-local.sh | 保留对应 Go 测试及 Python 字节码忽略检查。脚本通过语法检查。真实中间件和付费模型按需运行，本次未调用 |
| AC5 | PR 按编号隔离，主干保留串行组 | Go 检查触发器、并发组和发布依赖。未在生产制造失败或并发发布 |

## 后续

[PR #15](https://github.com/red060324/XiaoLanHe/pull/15) 的[首轮 Linux 检查](https://github.com/red060324/XiaoLanHe/actions/runs/50277489609)通过。6a8d316 仅触发统一工作流，Go 测试与前端 107 项通过，镜像推送和 ECS 部署均跳过。最终提交状态以 PR 当前检查为准。没有改分支保护。合并须另行批准。合并后跟踪对应 SHA 的部署结果和健康探测。若失败，先核对线上版本，参考上一健康版本 78476d3，经授权后恢复。工作流可通过回退 PR 撤销。

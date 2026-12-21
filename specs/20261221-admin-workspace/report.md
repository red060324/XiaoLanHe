# 管理员工作区 P1 验收记录

|E|对象|状态|数量|证据|
|---|---|---|---|---|
|E1|T1|DONE|2|App 头像菜单与 AdminWorkspace 导航，AccountSettings 去除管理组件及文档预取。见 V1、V2|
|E2|T2|DONE|2|adminRoute、History 和按页挂载。见 V3、V4|
|E3|T3|DONE|2|AdminGate、接口拒绝复核、请求代次与中止。见 V5、V6|
|E4|T4|DONE|2|游戏来源恢复、图谱助手与社区管理回归。见 V7、V8|
|E5|T5|DONE|3|CommunityAdmin 拆开加载，复用 FlashSaleAdmin，抽取 KnowledgeAdmin。见 V9 至 V11|
|E6|T6|TODO|0|合入并完成 ECS 部署后核验 V12|
|E7|V1|PASS|3|workspace 与 session 覆盖游客、普通账号、管理员。测试先复现旧设置页发出 1 次文档请求，修改后管理员进入个人中心为 0，顶栏无图谱按钮|
|E8|V2|PASS|4|1280 和 375 宽进入五个工具，900/901 验证抽屉断点，Esc 返回焦点，窄屏点选导航。ChannelPicker 测试断言分区与话题不互相请求|
|E9|V3|PASS|2|workspace 在桌面与窄屏直达并刷新五个子页，桌面后退、前进与未知地址返回首页通过|
|E10|V4|PASS|1|front 从文档切到图谱，空框 400ms 无联想请求，输入 12 点选 12 GB RAM，检查详情再返回全局|
|E11|V5|PASS|3|permissions 使用真实会话访问文档、追踪、图谱、标签、创建与话题写入，游客 401、普通用户 403。跨站 403 且话题表未变，无 Origin 管理员成功写入，未知 API 404。秒杀未启用时为 404，启用路由由 TestAdminFlashSaleHTTP 验证|
|E12|V6|PASS|7|session、workspace 注入延迟、断网、401、403 后降权、403 后仍为管理员，检查无自动重试循环。真实登出与换号通过。api.test.ts 延迟旧 403，在下一会话验证信号已中止且无错误通知|
|E13|V7|PASS|4|front 验证艾尔登法环名称与图谱查询、后退、刷新返回、无效 slug 回退，图谱问助手打开抽屉并收到本地流接口成功响应。session 验证登录只回本地子页|
|E14|V8|PASS|2|front 使用别名选分区并发布，详情置顶加精后 SQL 检查两个标记，往返后台重新筛选可见|
|E15|V9|PASS|2|actions 对分区和话题分别注入保存 500，保留输入、重试、真实落库并刷新读取，保存话题后分区仍在|
|E16|V10|PASS|3|actions 受控接口完成秒杀草稿、编辑、激活、取消，404 与 503 提示分离。workspace 另验证真实关闭态。Go 秒杀入口两项定向测试通过|
|E17|V11|PASS|5|actions 模拟文档创建、追踪、分页、删除、挂起追踪后离页，释放响应后无旧提示、无页面异常。workspace 真实文档列表经本地 LightRAG 桩返回|
|E18|V12|TODO|0|发布后用实际管理员会话直达和刷新 /admin、/admin/channels、/admin/graph、/admin/unknown，确认内容及回退|

## Scope

| Item | Value |
|---|---|
| Authoritative spec | specs/20261221-admin-workspace/spec.md |
| Branch / commit | codex/admin-workspace，基线 63504638 |
| Pull request | 同名分支向 master 发起的 PR，检查结果以该 PR 最新提交为准 |
| Affected modules | frontend/xiaolanhe-web 的入口、账户、社区管理、知识与秒杀页面 |
| API/config/storage changes | 无契约、配置、存储或服务端变更，沿用原有角色和来源检查 |

## Artifacts

| Artifact | Required | Status | Evidence |
|---|---|---|---|
| spec.md | yes | PASS | AC1 至 AC5，review.md 记录用户批准 |
| plan.md | yes | PASS | 同一 SPA 内的路由、权限与返回路径 |
| tasks.md | yes | PASS | T1 至 T5 完成，T6 发布后验证 |
| test-plan.md | yes | PASS | V1 至 V11 已执行，V12 为发布项 |
| data-model.md / contracts/ | no | N/A | 未改协议或数据模型 |
| report.md | yes | PASS | 本文件与本地测试日志 |

## Gates

| Gate | Status | Evidence |
|---|---|---|
| Human spec/design approval | PASS | review.md 的 Approval 与最终评审摘要一致 |
| All PRE_MERGE tasks complete | PASS | E1 至 E5 |
| Final diff-to-requirement traceability | PASS | AC1 至 AC5 各对应同序任务，见上表 |
| Architecture boundary check | PASS | make verify 与 make pr-check BASE_REF=origin/master，变更限定前端及本规格 |
| Go tests/vet/format | PASS | make verify |
| Race tests when applicable | N/A | 无 Go 变更，前端响应乱序见 V6、V11 |
| Frontend build when applicable | PASS | 13 个 Vitest 文件，142 项通过。生产入口 295761 / 512000 字节，仍有异步大包提醒 |
| Storage/provider integration | PASS | 临时 PostgreSQL、Redis，真实 Hertz 入口，本地模型和 LightRAG 桩 |
| HTTP/SSE or E2E verification | PASS | Chrome 无头浏览器，375 宽模拟触控，非真机。setup、session、front、actions、permissions、workspace 六组退出码均为 0，记录 41 个检查点，含建号和登录 |
| CI | PENDING | 创建 PR 后跟踪 GitHub 检查，未通过前不合入 |
| Sensitive-data/temporary-fixture review | PASS | 临时账号、测试服务、截图和脚本均在仓库外 |
| Migration and rollback | PASS | 无迁移，回退本次前端提交并重新构建即可 |
| Observability evidence | PASS | 浏览器请求状态、页面错误和隔离库写入断言，未新建监控系统 |

## Residual Risk

| Risk | Owner | Mitigation | Accept / Block |
|---|---|---|---|
| 实际反代深链回退 | 发布负责人 | 部署后逐项核验 V12，失败回滚 | 阻止上线验收收口 |
| 隔离服务无 RocketMQ，未运行真实秒杀消费链路 | 维护者 | 启用态使用受控 API 与 Go 注册路由测试，未改消费者 | 接受 |
| 其他设备撤权到本页下一次请求之间的时间差 | 维护者 | 服务端逐请求鉴权，前端在拒绝后卸载并复核 | 接受 |

## Decision

- 已具备评审条件。合入和生产发布等待 CI 与人工批准。
- 首轮环境缺少 RocketMQ，改用计划内夹具。补齐 LightRAG 分页桩、修正话题输入定位和窄屏重复标题后重跑。未访问生产数据，未调用付费模型。
- 后续按 T6 核验实际入口。业务监控和日志观测不在本次范围内。

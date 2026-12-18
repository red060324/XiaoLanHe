# 测试计划

从仓库根目录执行。使用隔离 PostgreSQL 17、Redis 及本地前端，真实生产数据和付费接口不参与。每个条目记录实际用例数、命令、结果和阻塞原因。仅编译或零测试不算通过。

| ID | Class | 场景与预期 | 验收 | 命令或证据 | 状态 |
|---|---|---|---|---|---|
| V1 | PRE_MERGE | 0、1、2 分区可用，重复、超限、禁用被拒。话题 0、5、6 个及 24、25 字边界、全半角井号、大小写去重、纯正文 | AC3–AC5 | go test -count=1 ./internal/community/... ./internal/catalog/... | DONE |
| V2 | PRE_MERGE | HTTP 旧 gameId、缺省、显式清空及冲突，游客、非作者、非管理员、跨站请求、恶意图标 URL、取消请求，错误码与脱敏符合方案 | AC2–AC7 | HTTP 路由和 Presenter 断言、请求样本 | DONE |
| V3 | PRE_MERGE | 空库和已运行 003 的旧库迁移、重复启动、锁竞争超时和失败回滚后无残留版本、回填逐帖对账与耗时、旧列双写、失效引用及旧镜像只读回退 | AC3、AC7 | make postgres-live 及隔离库升级与回退日志 | DONE |
| V4 | PRE_MERGE | 并发关注、取消、改帖失败回滚，无孤立行。一个帖子属于两分区，两边可见，全部流及收藏不重，评论计数不翻倍，分页无漏项 | AC3、AC6、AC7 | 隔离库集成、go test -race -count=1 ./internal/community/... ./migrations/postgres/... | DONE |
| V5 | PRE_MERGE | 多于 20 款，别名、大小写、空讨论、热门全关注、无活动，隐藏与删除不计。三路推荐、精华、收藏、话题组合、Redis 与向量故障、助手只读兼容 | AC1、AC2、AC6、AC7 | 查询计划、推荐回归、make eval | DONE |
| V6 | PRE_MERGE | 搜索游戏库不影响社区。登录关注后另一会话可见，切号不串数据。切换分区、快速搜索和慢响应、空态、热榜、收藏及管理权限 | AC1–AC3、AC6 | CommunityPage、App、账号管理 Vitest | DONE |
| V7 | PRE_MERGE | 新建与编辑预选可移除、草稿冲突、Markdown 预览、失败重试。正文 test #test 无话题链接。底部输入 test 后列表及详情独立显示 #test，改名或移除均不改正文。标题正文必填，分区与话题均可留空，也可以只关联话题 | AC4、AC5、AC7 | PostComposerPage、编辑、详情测试及 make web-test | DONE |
| V8 | PRE_MERGE | 375 和 1240 像素下标题正文在上，工具在下，无水平溢出。检查键盘、焦点、中文输入法、回车、官方推荐、话题精确筛选和清除 | AC1–AC6 | 真实构建浏览器截图、make web-build，入口不超过 512000 字节 | DONE |
| V9 | PRE_MERGE | 依赖方向、格式、竞态、文档、静态迁移、全仓测试和构建通过。最终差异逐项映射 | AC1–AC7 | make pr-check BASE_REF=origin/master、make verify、make ci BASE_REF=origin/master、GitHub PR 检查通过且发布作业跳过、git diff --check | BLOCKED |
| V10 | ROLLOUT | 发布前核实单写和备份，获批上线后查 healthz、readyz、分区和旧帖读取，核对统计与异常率。共享环境写入另需授权，异常按计划回退 | AC1–AC7 | 部署版本、探针与日志 | TODO |

没有修改 Agent 编排、SSE 协议或真实模型供应商，不做外部模型调用、知识库重建或相关破坏性测试。原型截图仅供对照。V1–V9 全通过并对照 docs/reference/readiness-checklist.md 后才能进入合并评审。


## 改造前基线 a5f9627

- 社区、目录和迁移目录 7 个有测试的 Go 包通过。
- 前端 10 个测试文件、107 项通过。测试环境报告 canvas 未实现的已有提示。
- 临时 PostgreSQL 17 隔离实例执行 make postgres-live 通过，001–003 重复迁移幂等，pg_trgm 和 vector 已加载。测试后实例已停止。
- 上述结果仅为现有版本基线，不能代替 V1–V10 的新版验证。

### V11 · PRE_MERGE · AC8

检查从社区和详情进入新建、编辑、预览，入口与抽屉均不在 DOM。退出创作后恢复入口且抽屉保持收起。在 375、960、961 和 1240 像素宽度上用 Chrome 验证。状态 DONE。

# 社区 V3 · 二次评审后的交付记录

[PR #16](https://github.com/red060324/XiaoLanHe/pull/16) 保持草稿。此次在 codex/community-v3 同步 233b4d7，延续[原版报告](https://github.com/red060324/XiaoLanHe/blob/a5caff865de13f08fa57859004b3c50b45d70ffc/specs/20261218-community-v3/report.md)。原版失败见[对照记录](evidence/reproduction.md)。[范围审批与复审](review.md)对应 [Spec](spec.md)、[方案](plan.md)、[任务](tasks.md)与[测试](test-plan.md)。

## 逐项核对

每项数量按验收组、样本或组合记录，同一脚本可为多项提供证据，不累加为用例总数。V12 的结果只覆盖跨会话，不代表已实测两台物理设备。

|E|对象|状态|数量|证据|
|---|---|---|---|---|
|E1|V1|PASS|2|flow 和 discovery 实联，32 款游戏，老头环、XKABC、零帖、清空搜索和库内筛选互不影响|
|E2|T1|DONE|1|AC1 对照 V1，结果见上行|
|E3|V2|PASS|3|热门空态入口、七日参与人数对照、九天前和隐藏帖排除、关注仍上榜，结合渠道数据库测试|
|E4|T2|DONE|1|AC2 对照 V2，结果见上行|
|E5|V3|PASS|4|flow、posts、featured、social 的两种视口与关键词、话题、精华、收藏、排序，ChannelPicker 延迟返回单测|
|E6|T3|DONE|1|AC3 对照 V3，结果见上行|
|E7|V4|PASS|4|discovery 验证目录改名、坏封面首字、普通账号403和非法图标400。admin 验证新建、改名、停用和持久化|
|E8|T4|DONE|1|AC4 对照 V4，结果见上行|
|E9|V5|PASS|3|admin 修改顺序刷新，flow 共存官方和自建项，posts 无分类发布|
|E10|T5|DONE|1|AC5 对照 V5，结果见上行|
|E11|V6|PASS|2|posts 两个零分区样本均在全部讨论可见，SQL 关联数为零，boundaries 拒绝空标题和正文|
|E12|T6|DONE|1|AC6 对照 V6，结果见上行|
|E13|V7|PASS|4|flow 分区预选与第三项禁选，extra 游戏详情预选移除，edit 清空，boundaries 拒绝重复|
|E14|T7|DONE|1|AC7 对照 V7，结果见上行|
|E15|V8|PASS|5|extra 在列表与详情逐次验证无、test、改名、移除、重加 test，正文 test #test 未变|
|E16|T8|DONE|1|AC8 对照 V8，结果见上行|
|E17|V9|PASS|3|PostComposerPage 输入法和回车单测，boundaries 检查24及25字、5及6项、井号与重复|
|E18|T9|DONE|1|AC9 对照 V9，结果见上行|
|E19|V10|PASS|3|guest 游客登录恢复及同浏览器换号，social 非作者拒绝，旧草稿恢复 Vitest 通过|
|E20|T10|DONE|1|AC10 对照 V10，结果见上行|
|E21|V11|PASS|24|navigation 六个宽度分别核对新建、编辑及两类预览无悬浮按钮，退出恢复。App 测试核对抽屉|
|E22|T11|DONE|1|AC11 对照 V11，结果见上行|
|E23|V12|PASS|2|flow 同账号独立浏览器上下文读关注，edit 取消后另一会话同步。未使用两台物理设备|
|E24|T12|DONE|1|AC12 对照 V12，结果见上行|
|E25|V13|PASS|7|multi 两分区两游戏详情、旧 gameId、最新、推荐、先收藏后查，逐流目标出现一次。social 评论跨会话，数据库计数一致|
|E26|T13|DONE|1|AC13 对照 V13，结果见上行|
|E27|V14|PASS|4|旧 gameId 新建、同值更新双关联保留、改首游戏409、缺省及清空，SQL 投影差异为零|
|E28|T14|DONE|1|AC14 对照 V14，结果见上行|
|E29|V15|PASS|2|make postgres-live 空库双启动，TestCommunityUpgrade 从003升级两次，有游戏与空游戏逐帖对照|
|E30|T15|DONE|1|AC15 对照 V15，结果见上行|
|E31|V16|PASS|2|TestCommunityUpgrade 持锁超时与已回填1行后注入错误，分别独立连接查旧帖及版本，原始004重试成功|
|E32|T16|DONE|1|AC16 对照 V16，结果见上行|
|E33|V17|PASS|1|隔离临时库先停新版，旧版数据库角色仅读社区表，GET 读到首游戏，恢复新版后两条关联及正文完整|
|E34|T17|DONE|1|AC17 对照 V17，结果见上行|
|E35|V18|PASS|24|navigation 四个页面各6宽度真实点击，等待社区列表或空态，无品牌绕行，文档不超请求宽度|
|E36|T18|DONE|1|AC18 对照 V18，结果见上行|
|E37|V19|PASS|2|disabled 在新建和编辑时分别停用，404 channel_unavailable，输入保留、失败无残留、错误移除、重试成功|
|E38|T19|DONE|1|AC19 对照 V19，结果见上行|
|E39|V20|PASS|5|multi 首游戏及旧 gameId 返回 game_not_found，第二项 channel_unavailable，缺帖 not_found。extra 停用游戏实测及旧官方归属保留，Vitest 网络错误不误报|
|E40|T20|DONE|1|AC20 对照 V20，结果见上行|
|E41|V21|PASS|24|navigation 六档宽度四种编辑状态测文本行框、容器宽度与页面溢出，详情编辑保存成功|
|E42|T21|DONE|1|AC21 对照 V21，结果见上行|
|E43|V22|PASS|5|Go 竞态、并发关注和取消、向量失败降级、HTTP 权限与跨站、离线 eval，实联数据库五项差异为零|
|E44|T22|DONE|1|AC22 对照 V22，结果见上行|
|E45|V23|BLOCKED|0|部署声明更新 xiaolanhe 单服务，不能证明实际环境无其他写入方，也未取得生产备份及恢复证据。禁止据此发布|
|E46|T23|BLOCKED|0|AC23 对照 V23，缺生产证据|
|E47|V24|TODO|0|合并及发布尚未授权，未运行生产探针或迁移|
|E48|T24|TODO|0|AC24 对照 V24，待另行授权|

## 验证过程

- 初始 a5caff8 在登录后助手和游戏库的 375、390 宽度共四处无法点击，详情编辑文字断行，失效分区提示英文。修改前新增的前端断言四项失败。修改后 API 和创作页定向 32/32 通过，前端全量 119/119 通过。生产入口 298906/512000 字节。保留 Vite 大型懒加载块与 jsdom canvas 提示。
- 真实社区 HTTP、Chrome、本机 PostgreSQL 17 及 Redis。12 组检查 117 项，另两次独立环境补测 9 和 8 项，不重复计算这两次环境的注册准备。包含重复登录，未用真机。375、390、768、960、961、1240 各实际点击四页社区入口。原始结果按组为 setup 9，admin 7，flow 11，posts 8，social 10，featured 4，edit 6，guest 5，disabled 8，boundaries 6，navigation 30，multi 13。查询孤立行、首游戏投影、评论、收藏、点赞的差异均为零。模型及知识服务使用本地桩，测试环境未开启秒杀和真实知识服务，管理页对应 404、502 不作为业务验收。
- 在两个新建空库中运行 make postgres-live 与带 XLH_COMMUNITY_EMPTY_TEST_DSN 的 go test -v -race -count=1 ./internal/community/... ./migrations/postgres/...。六个包通过。锁冲突报 context deadline exceeded，临时 004 副本在回填后报告 test backfilled 1 rows，两个场景分别验证事务回滚。未修改生产 SQL。
- V17 使用本地编译的同一代码版本执行切换，未实际替换线上镜像。旧版 233b4d7 二进制 SHA-256 为 08df48c14a79f64d3880661a77453c7675a661e673d03f4342a3465725e21076。新版二进制 SHA-256 为 975453de5fc7fdcad01fa616ef699a6aa07d7653754274a081aea9e11db09ccd。先停止新版，旧版角色只有社区表读取权，旧服务读到游戏1，恢复新版后依次读到 game:1 和 game:2，正文相同。

## 差异与发布

- AC1–AC13、AC18、AC21 映射到 App、CommunityPage、ChannelPicker、AccountSettings、PostComposerPage、样式与 Web 测试。AC14–AC17、AC19–AC22 映射到 community 领域、服务、HTTP、Presenter、PostgreSQL、004、客户端错误解析与测试。相对主干共29个业务及测试文件，其余为此规格。无新中间件、付费调用或助手写入能力。
- AC23、AC24 尚未完成。维护者需在发布前核对可恢复备份、旧写入端及实际迁移预算。旧版保护性回退保留关系表并限制写入。未取得合并和部署许可，不在生产验证写入。

## 原 V9 复测与交接

- make pr-check BASE_REF=origin/master 通过，含格式、vet、架构、漂移、流程 24 项、Go 56 个有测试包和前端 119 项。git diff --check、make spec-check 与严格评审检查通过，最终远端检查以 PR 提交版本为准。
- macOS 默认临时目录下 make verify、make ci BASE_REF=origin/master 均在 LightRAG 的目录断言失败，实际 02750，期望 0750。独立运行同一个测试曾通过。用 mktemp -d /private/tmp/xlh-checks-XXXXXX 建立独立 TMPDIR 后在相同代码上从头执行上述两个完整目标均通过，含离线 eval、权限组 190/190、全仓竞态和生产构建。未修改断言或过滤用例。复测通过不证明默认目录差异已永久消失。
- 状态 VERIFYING。合并前保留 T23 阻塞和 T24 待办。实际终端覆盖为 Chrome 触摸模拟与跨会话验证，未验证物理设备差异。需要真实备份可恢复的记录和旧服务写入范围证据。没有代为停写、备份、迁移或发布。

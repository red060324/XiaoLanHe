# 开发任务

按依赖顺序执行。证据列列出待提交材料，实际结果在实施期间更新。任何 PRE_MERGE 未通过均不能标为 READY。

| ID | Class | Status | 任务 | 验收 | 证据 |
|---|---|---|---|---|---|
| T1 | PRE_MERGE | DONE | 建立新旧请求与响应、领域规则和错误测试 | AC3–AC7 | V1、V2 |
| T2 | PRE_MERGE | DONE | 实现分区、话题和跟随用例，定义存储契约 | AC2–AC5 | V1、V2 |
| T3 | PRE_MERGE | DONE | 新增 004、回填及事务适配，演练锁竞争、差异校验与失败回退 | AC3、AC6、AC7 | V3、V4 |
| T4 | PRE_MERGE | DONE | 扩展各列表、三个推荐来源、游戏详情、热度与搜索，接入路由和依赖 | AC1–AC3、AC6、AC7 | V2、V4、V5 |
| T5 | PRE_MERGE | DONE | 实现双栏、窄屏切换、发现、关注、管理与话题检索 | AC1–AC3、AC6 | V6、V8 |
| T6 | PRE_MERGE | DONE | 统一新建与编辑，处理草稿和底部话题交互 | AC4、AC5、AC7 | V7、V8 |
| T7 | PRE_MERGE | BLOCKED | 集成验证、全量门禁、PR 检查、按最终差异填写 report.md | AC1–AC7 | V1–V9、最终差异及就绪清单 |
| T8 | ROLLOUT | TODO | 合并前确认写入隔离和备份，获准合并后观察流水线，复核健康、迁移与用户路径 | AC1–AC7 | V10、发布记录 |
| T9 | FOLLOW_UP | TODO | 若聚合出现持续慢查询，由社区维护者评估独立话题索引或预聚合 | AC6 | 查询计划与延迟基线 |
| T10 | PRE_MERGE | DONE | 统一创作期间的助手显示规则 | AC8 | V11 |

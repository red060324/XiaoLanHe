# 测试计划

仅使用临时 Git 仓库、临时 Skill 目录和合成事件，保留用户工作区。

| ID | 类别 | 用例与预期 | 证据 | 状态 |
|---|---|---|---|---|
| V1 | PRE_MERGE | 本地独有规则不丢失，二次同步无差异，未管理目录保持原样 | 临时目录文件摘要、dry-run | DONE |
| V2 | PRE_MERGE | 主干 0 提醒、1 静默。错误 JSON、缺失序号、无 Git、超时静默 | 原始 stdin 管道、退出状态和 JSON 断言 | DONE |
| V3 | PRE_MERGE | 顶层与子目录、缺基线、无规格、未跟踪三件套、Full 缺 plan、DRAFT、批准、分支不符、多规格、含空格路径 | 隔离 Git 状态矩阵 | DONE |
| V4 | PRE_MERGE | 两种事件相同建议，各自符合协议。合成敏感文本不出现在输出，单个事件仅注入一次 | Python 单测、JSON 配置解析 | DONE |
| V5 | PRE_MERGE | 检查 Git 转调和 pre-commit 可见性，缺失时准确报告，用户级配置不变 | 自检输出及配置前后对照 | DONE |
| V6 | PRE_MERGE | git diff --check、make hooks、make spec-drift、make verify、make ci 和已有 PR 检查 | 记录执行量和跳过项 | BLOCKED |
| V7 | ROLLOUT | 两端项目会话各验证一次真实提醒及静默；仓库外会话无误触发 | 版本、信任状态、脱敏结果 | TODO |
| V8 | PRE_MERGE | 空 HOME、无全局 Skill 和客户端 Hook 的干净副本，验证 README 入口、同源技能及分支状态输出 | 离线测试和副本复验 | DONE |

无游戏业务逻辑、模型、数据库和前端变更，无新增相关专项用例。全部 PRE_MERGE 通过后才可标记 READY，客户端未实测时不得宣称启用成功。

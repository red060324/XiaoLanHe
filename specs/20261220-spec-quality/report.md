# 第一阶段交付记录

基线 a5f9627，分支 codex/spec-quality-v2。按旧规则批准本次改造，新建规格从工具进入基线后使用 Format 2。未对历史文档补签审批。以下证据限于流程工具。

|验收与测试|实际改动与证据|
|---|---|
|AC1、V1|AGENTS.md 和四个仓库 Skill 通过相对路径互联。人工核对 Fast、Lite、Full 入口及缺插件降级，make hooks 检查相对链接。|
|AC2、AC3、V2–V4|spec_quality.py 的 research、scope 和 review 检查基线、证据及未决范围。参考 test_research、test_scope、test_review、test_legacy_and_reminder 和 [独立读者演练](review.md)。|
|AC4、AC5、V5–V7|test_confirmed_and_orphan、test_appendix、test_review、test_approved_change_invalidated、test_unresolved_optional_review 检查确认、断链、附录、失效和退回。|
|AC6、V8–V10|spec_reminder.py、Git pre-commit、Makefile、spec_quality.py 区分提醒、暂存和工作区。test_workflow.py、test_drift、test_fast_docs 及历史格式样例覆盖本机、缺基线和分离 HEAD。|
|AC7、V11–V12|test_complete、test_placeholder、test_rollout_required_only_after_ready 覆盖逐项证据。人工核对测试 Skill 的移动入口反例。仅有社区内部截图，无法证明登录后从助手页点击成功。未重跑业务 E2E。|
|AC8、V13|test_complete 预览不写入，过期摘要和持锁时拒绝写入，释放锁后重试、重复应用、回执失配均验证。未主动杀进程模拟突然断电。|
|AC1–AC8、V14|make pr-check BASE_REF=origin/master 首次被本机 Go 缓存权限阻止，获准重跑后通过。该轮包含 21 项流程测试、54 个 Go 测试包、Vitest 107/107。随后增加断言和用例，make workflow-test 单独复测 24/24。临时库另以 Make 调用调研、范围、结构、差异和严格评审入口成功。最终提交检查以本分支 PR 的 Actions 为准。|
|V15|待合并授权。未推送镜像、未部署，不能从本地结果推断线上状态。|

## 限制与回退

Git 引用验证和内容摘要只能判断记录是否自洽，读者仍要核对语义与授权。旧规格保留原位置。已开发但尚未合并的业务分支需按新基线适配。没有调整 Go、Web、数据库、分支保护或工作流触发器。无外部模型、共享环境写入或生产演练。前端保留已有 canvas 提示。

T6 的远端运行链接和最终提交由 PR 记录。T7 只在授权合并后执行。若工具误判，保留证据并用获批 PR 修正规则或撤回入口，保留已有规格和回执。

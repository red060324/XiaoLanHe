# 知识图谱搜索 P0 验证记录

|E|对象|状态|数量|证据|
|---|---|---|---|---|
|E1|T1|DONE|2|KnowledgeGraphPage.tsx 移除初始化标签请求与快捷列表，styles.css 调整下拉与侧栏布局。见 V1、V2|
|E2|T2|DONE|2|全局按钮与联想查询分离，保留星号 API。见 V3、V4|
|E3|T3|DONE|2|键盘、触控、输入法与过时请求处理。见 V5、V6|
|E4|T4|DONE|7|V1 至 V7 实联通过，生产构建与 make pr-check 通过|
|E5|V1|PASS|8|所有视口用 elementFromPoint 检查建议中心并实际点选，定位请求与选中项一致|
|E6|V2|PASS|8|登录后进入图谱，未出现快捷行且首次联想请求计数为零|
|E7|V3|PASS|8|空框、纯空格、星号输入各等待 350ms，标签请求保持零，提交星号后输入框清空|
|E8|V4|PASS|8|查询 12 返回两个规格，选取后全局按钮命中、请求星号并清空输入。组件测试另核对原序|
|E9|V5|PASS|4|鼠标和触摸模拟、键盘回车、Esc 后重新展开、组合输入期间抑制联想。组件测试断言 IME 回车不选中|
|E10|V6|PASS|2|延迟 A 请求，AB 后释放，列表仅 AB。拦截一次标签查询返回 500，手工定位 200，恢复联想成功|
|E11|V7|PASS|1|游戏库搜索艾尔登法环，查看图谱带入名称，改为 3 跳和 300 节点逐次核对请求。无 API、路由改动|

## 验证范围与重试

基线 3d4eb11。实际业务差异限于 frontend/xiaolanhe-web/src 下的 components/KnowledgeGraphPage.tsx、同名单测和 styles.css。AC1 至 AC4 的映射见任务表。

- 旧版管理员在宽 1240 的 Chrome 页面复现，交叠点命中 xlh-kg-preset-pill。另见 [隔离对照](evidence/hit-test.md)。
- npm --prefix frontend/xiaolanhe-web test -- KnowledgeGraphPage.test.tsx 首次 4 个新用例均因缺少搜索组合框而失败。改造后修正测试查询范围，避免把跳数等原生选项计入联想。补测 Esc 后按下键重开，先失败再修复。最终 5 项通过。
- 本地 python3 lab.py 启动临时 PostgreSQL 17、Redis、实际 Go 服务与生产构建的 Web，通过 Playwright 驱动 Chrome。LightRAG 和模型使用受控夹具。首次 901 宽发现详情面板覆盖全局按钮，改为给右侧面板留出空间，复测按钮命中及实际点击。
- 最终浏览器测试的请求与实际宽度一致，为 390、400、401、640、641、900、901、1280 CSS 像素。环境准备 9 项，图谱脚本 22 项含 8 次管理员登录，前五档启用移动触控模拟。唯一预期错误为注入的联想 500。未验证真机、Safari、系统中文输入法及真实外部知识服务。脚本和截图为本次本地证据，仓库可重复运行组件测试。

- npm --prefix frontend/xiaolanhe-web run build 通过，入口为 298906 字节，预算 512000 字节。仍有大分块提示。make pr-check BASE_REF=origin/master 通过，24 项流程测试、56 个有测试的 Go 包、11 个前端测试文件共 122 项通过。单测环境没有 Canvas，图谱渲染另在 Chrome 验证。

## 发布与回退

本次不含管理后台迁移、生产配置和数据变更。尚未合并或部署。若上线后搜索或图谱定位退化，可回退本次前端变更，无数据库迁移。后端全量取标签的开销仍在。

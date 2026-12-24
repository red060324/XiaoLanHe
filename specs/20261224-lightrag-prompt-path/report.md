# AC1 交付记录

|E|对象|状态|数量|证据|
|---|---|---|---|---|
|E1|T1|DONE|3|以 e844617 为基线，修改 ECS Compose 文件名和只读挂载、Dockerfile.ecs 的 COPY 位置及部署测试。未改 YAML 内容、工作流及业务代码。|
|E2|V1|PASS|1|go test -count=1 -v ./deploy -run TestObservabilityConfigsAndECS2GResourceBounds 在旧 Compose 报绝对路径错误，修复后通过真实文件断言。|
|E3|V2|PASS|4|同轮运行 TestLightRAGEntityPromptAndComposeNegativeValidation，正确夹具通过，绝对路径、旧目录、可写挂载、废弃变量四个子测试均按预期拦截。|

两项测试通过同一个 -run 正则执行。make pr-check BASE_REF=origin/master 通过，含 32 项工作流、全量 Go、17 个前端测试文件共 160 项。测试环境提示 canvas 未实现，未导致用例失败。git diff --check 通过。

仅提 PR，不合并。本轮未重建镜像、未触发部署。R1 来自 PR #29 的现有镜像对照实验。本次未执行 make ci、真实中间件集成。主干尚未修正时再次同步 Compose 可能覆盖临时修正，重启前应核对文件名与挂载目标。

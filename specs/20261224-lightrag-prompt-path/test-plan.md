# 验证

|V|阶段|场景|环境|操作|断言|
|---|---|---|---|---|---|
|V1|PRE_MERGE|S1|Go 部署测试|go test -count=1 -v ./deploy -run 'TestObservabilityConfigsAndECS2GResourceBounds'|真实 Compose 变量、只读目标、镜像 COPY 匹配 S1，原配置先失败，修复后通过|
|V2|PRE_MERGE|S2|Go 反例|go test -count=1 -v ./deploy -run TestLightRAGEntityPromptAndComposeNegativeValidation|有效基线通过，每次仅引入一种错误并检查对应失败原因。再执行 make pr-check BASE_REF=origin/master|

不触发新部署。R1 为前次线上同路径加载记录，本轮静态测试不替代镜像实测。

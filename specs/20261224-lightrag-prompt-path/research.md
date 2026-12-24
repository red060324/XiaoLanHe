# 启动失败复现

|U|原话|出处|
|---|---|---|
|U1|批准修复并提 PR，先不合并|2026-12-24 用户确认沿用 AC3/V3，改用纯文件名、挂载至 /app/prompts/entity_type/ 并增加路径回归测试|

|R|类型|定位|结论|边界|
|---|---|---|---|---|
|R1|file|evidence/loader.md|解析器在读文件前拒绝绝对路径，同一份 YAML 改路径后可加载，排除内容错误|1.5.7 默认目录|
|R2|git|deploy/docker-compose.ecs-2g.yml#L110-L125|环境变量和只读挂载均指向旧位置|仅 ECS 服务|
|R3|git|deploy/observability_config_test.go#L208-L269|旧断言要求绝对路径，挂载仅匹配子串|静态检查无法替代启动|
|R4|git|deploy/lightrag/Dockerfile.ecs#L19-L22|镜像复制到旧位置|与挂载对齐，保留文件内容|

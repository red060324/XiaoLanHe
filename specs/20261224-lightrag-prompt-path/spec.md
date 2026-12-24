# 修复 LightRAG 实体提示文件路径

- Format: 2
- Status: READY
- Mode: FULL
- Risk: normal
- Branch: fix/lightrag-prompt-path
- Base: e844617a162d65cc70dcc8a6b86246b117a69b8d
- Owner: Codex

## 最小范围

|I|类型|来源|行为|删除后果|更小替代|确认|
|---|---|---|---|---|---|---|
|I1|USER|U1|修复 ECS 提示文件路径，回归验证后提 PR，保持未合并|下一次同步恢复无效配置|仅改线上会被覆盖|-|
|I2|REQUIRED|I1 R1 R2 R4|让镜像内文件、只读挂载和文件名对应同一默认目录|旧挂载无法由默认目录找到，镜像重建时仍复制到错误位置|只改变量不足以定位文件|-|
|I3|EXISTING|R3|保留禁用 ENTITY_TYPES 和分块校验|无关配置回退难以发现|复用现有校验器|-|

## 验收

|AC|范围|结果|
|---|---|---|
|AC1|I1 I2 I3|承接原 AC3/V3，1.5.7 从默认目录读取实体提示文件，保持分块和只读挂载，路径错误可由测试检出。仅提 PR。|

|S|验收|前提|操作|预期|
|---|---|---|---|---|
|S1|AC1|默认工作目录 /app|检查 ECS Compose 和镜像 COPY|变量仅为 entity_types_game.yaml，镜像与只读挂载目标均为 /app/prompts/entity_type/entity_types_game.yaml|
|S2|AC1|其余配置正确|分别恢复旧变量、旧挂载、读写挂载或废弃变量|各自独立被拒绝|

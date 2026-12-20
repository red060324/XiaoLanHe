# 用户需要解决的问题

- Format: 2
- Status: DRAFT
- Mode: LITE
- Risk: normal
- Branch: codex/feature
- Base: 替换为完整基线提交
- Owner: 替换为负责人

## 背景与限制

写明现状、用户目标、不做的事、歧义及后续纠正。Lite 在此插入 research-template.md 的 U 和 R 表，Full 使用独立 research.md。按 [Format 2](spec-quality.md) 替换示例。复制后更新指南相对链接。

## 最小范围

|I|类型|来源|行为|删除后果|更小替代|确认|
|---|---|---|---|---|---|---|
|I1|USER|U1|输入话题名|无法添加|复用输入框|-|
|I2|REQUIRED|I1 R1|保持正文不变|误改文章|不解析正文|-|

## 验收

|AC|范围|结果|
|---|---|---|
|AC1|I1 I2|直接添加话题，正文原样保留|

|S|验收|前提|操作|预期|
|---|---|---|---|---|
|S1|AC1|正文已有 #test|添加话题 test|正文不变，单独显示话题|

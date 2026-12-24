2026-12-24，PR #29 发布时，ECS 现有 LightRAG 1.5.7 镜像，默认工作目录 /app。
同镜像运行 Python，给 resolve_entity_type_prompt_path 传 /app/entity_types_game.yaml，得到 ValueError，ENTITY_TYPE_PROMPT_FILE must be a file name only. Files are loaded from PROMPT_DIR/entity_type (PROMPT_DIR defaults to ./prompts).
只读挂载相同 YAML 到 /app/prompts/entity_type/entity_types_game.yaml，传 entity_types_game.yaml。解析得到上述挂载路径，load_entity_extraction_prompt_profile 返回 entity_types_guidance、entity_extraction_examples、entity_extraction_json_examples。服务健康检查通过，分块参数 800/80。未测试自定义 PROMPT_DIR。

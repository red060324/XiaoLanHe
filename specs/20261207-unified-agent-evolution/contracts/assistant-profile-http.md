# Assistant Profile & Auto-Memory HTTP Contract

- Status: `DRAFT`
- Authoritative spec: [../spec.md](../spec.md)
- Supersedes: `../../20260904-advanced-ai-architecture/contracts/assistant-profile-http.md`

所有接口均要求有效的 `xlh_session` 登录会话 Cookie；所有写操作（`PUT` / `DELETE`）同时强制要求同源策略（Same-Origin）。响应错误统一采用仓库标准错误信封（携带 `requestId`），绝不返回对话原文、摘要、订单、已购权益或凭据。

## 1. `GET /api/me/assistant-profile`

返回 `200 OK`：

```json
{
  "profile": {
    "favoriteGenres": ["rpg", "metroidvania"],
    "preferredPlatforms": ["pc", "switch"],
    "defaultRegion": "CN",
    "preferredLanguages": ["zh-CN"],
    "maxPriceMinor": 20000,
    "currency": "CNY",
    "autoMemoryEnabled": false,
    "inferredPreferences": {
      "favoriteGenres": ["roguelike"],
      "preferredPlatforms": ["steam_deck"],
      "dislikedTags": ["horror"],
      "updatedAt": "2026-12-07T08:00:00Z"
    },
    "updatedAt": "2026-12-07T08:30:00Z"
  }
}
```

规则：
- 尚未保存过画像的登录用户返回空数组/空字符串、`autoMemoryEnabled: false`，省略 `maxPriceMinor`、`currency`、`inferredPreferences`（或为空时不填充 `updatedAt`）与顶层 `updatedAt`。
- 当 `autoMemoryEnabled` 为 `false` 但历史上曾提炼过且尚未清空自动记忆时，`inferredPreferences` 仍原样返回以便前端展示“已暂停（已冻结历史自动记忆，可手动清空）”，但后端编排器**绝不将其注入对话上下文**。

## 2. `PUT /api/me/assistant-profile`

更新用户显式助手偏好与 `autoMemoryEnabled` 开关状态，拒绝任何未知字段（`DisallowUnknownFields`，客户端不可通过 `PUT` 直接伪造写入 `inferredPreferences`），返回 `200 OK` 及保存后的完整 `profile` 视图：

```json
{
  "favoriteGenres": ["rpg", "metroidvania"],
  "preferredPlatforms": ["pc", "switch"],
  "defaultRegion": "CN",
  "preferredLanguages": ["zh-CN"],
  "maxPriceMinor": 20000,
  "currency": "CNY",
  "autoMemoryEnabled": false
}
```

校验与语义契约：
- `autoMemoryEnabled` 为布尔值；若旧客户端省略该字段，默认按 `false` 处理；
- 当 `autoMemoryEnabled` 从 `true` 更新为 `false` 时：**停止后续后台会话偏好提炼并立即停止向对话注入自动记忆，但数据库内已有的 `inferredPreferences` 保持冻结保留、不被删除**；
- 列表字段去空白、规范化、去重并保持用户顺序：`favoriteGenres` / `preferredPlatforms` 最多 10 项（每项 1~32 个 Unicode 字符），`preferredLanguages` 最多 5 项（每项 2~16 个安全 ASCII 字符）；
- `defaultRegion` 为空或 2~16 位大写 ASCII 字母/数字/`_-`；
- `maxPriceMinor`（`1..1,000,000,000` 分）与三位大写 `currency` 必须同时提供或同时省略；
- `$.assistant` 命名空间总 JSON 体积上限为 `4 KiB`。

## 3. `DELETE /api/me/assistant-profile/inferred`

清空当前登录用户由系统自动提炼的历史偏好（对应前端**“清空自动记忆”**按钮），返回 `204 No Content`，幂等：
- 仅移除 `inferredPreferences` 子结构并立即失效 Redis 画像读缓存；
- **保留**用户手动填写的显式偏好（`favoriteGenres`、`preferredPlatforms`、`defaultRegion`、`preferredLanguages`、`maxPriceMinor`、`currency`）以及当前的 `autoMemoryEnabled` 开关状态不变。

## 4. `DELETE /api/me/assistant-profile`

清空当前登录用户的全部助手偏好（对应前端**“清空偏好”**按钮），返回 `204 No Content`，幂等：
- 一并移除显式助手偏好、`autoMemoryEnabled`（恢复默认 `false`）及 `inferredPreferences`，并失效 Redis 画像缓存；
- 不影响账号信息、历史对话、帖子、优惠券、订单或已购权益。

## 5. Errors

| 条件 | HTTP | Code |
|---|---:|---|
| 非法 JSON、未知字段（含尝试直接传 `inferredPreferences`）、字段越界或超过 4 KiB | 400 | `invalid_request` |
| 未携带或过期的 `xlh_session` | 401 | `unauthenticated` |
| 写请求未通过同源校验 | 403 | `forbidden` |
| 存储不可用或请求超时 | 503 / 504 | 仓库统一依赖/超时错误码 |

# 业务错误码

所有错误响应格式：

```json
{
  "error": {
    "code": "FORBIDDEN",
    "message": "没有权限执行此操作",
    "message_key": "errors.forbidden"
  }
}
```

| HTTP 状态 | 错误码 | 消息键 | 说明 |
|---|---|---|---|
| 400 | `INVALID_REQUEST` | `errors.invalid_request` | 请求体或参数格式不正确 |
| 400 | `USERNAME_REQUIRED` | `errors.username_required` | 用户名为空 |
| 400 | `USERNAME_INVALID` | `errors.username_invalid` | 用户名不符合 3-64 位规则 |
| 400 | `PASSWORD_TOO_SHORT` | `errors.password_too_short` | 密码少于 8 位 |
| 400 | `OLD_PASSWORD_INCORRECT` | `errors.old_password_incorrect` | 修改密码时原密码错误 |
| 400 | `STANDALONE_ONLY` | `errors.standalone_only` | 该操作仅适用于普通部署 |
| 400 | `FNOS_ONLY` | `errors.fnos_only` | 该操作仅适用于飞牛模式 |
| 400 | `CANNOT_DISABLE_SELF` | `errors.cannot_disable_self` | 不能禁用当前登录账号 |
| 400 | `LAST_ADMIN` | `errors.last_admin` | 系统至少保留一个可用管理员 |
| 400 | `USER_NOT_EDITABLE` | `errors.user_not_editable` | 飞牛用户资料由飞牛系统管理 |
| 400 | `NAME_REQUIRED` | `errors.name_required` | 名称不能为空 |
| 400 | `NAME_TOO_LONG` | `errors.name_too_long` | 名称超过长度限制 |
| 400 | `INVALID_SETTING` | `errors.invalid_setting` | 系统设置值不合法 |
| 401 | `UNAUTHORIZED` | `errors.unauthorized` | 未登录或会话失效 |
| 401 | `INVALID_CREDENTIALS` | `errors.invalid_credentials` | 用户名或密码错误 |
| 403 | `FORBIDDEN` | `errors.forbidden` | 通用无权限 |
| 403 | `NOT_ADMIN` | `errors.not_admin` | 仅管理员可执行 |
| 403 | `DISABLED` | `errors.disabled` | 账号已被禁用 |
| 403 | `CSRF` | `errors.csrf` | CSRF 校验失败 |
| 404 | `NOT_FOUND` | `errors.not_found` | 资源不存在 |
| 404 | `USER_NOT_FOUND` | `errors.user_not_found` | 用户不存在 |
| 409 | `USERNAME_EXISTS` | `errors.username_exists` | 用户名已被占用 |
| 409 | `SETUP_REQUIRED` | `errors.setup_required` | 应用尚未初始化 |
| 409 | `SETUP_COMPLETED` | `errors.setup_completed` | 应用已完成初始化 |
| 429 | `RATE_LIMITED` | `errors.rate_limited` | 登录尝试次数过多 |
| 500 | `INTERNAL` | `errors.internal` | 服务器内部错误 |
| 501 | `NOT_IMPLEMENTED` | `errors.not_implemented` | 功能尚未实现（框架期占位） |

## 说明

- 普通用户调用管理员接口或业务写接口，统一返回 `403 NOT_ADMIN`。
- 管理员调用尚未实现的业务写接口，返回 `501 NOT_IMPLEMENTED`。
- 飞牛模式认证失败返回 401；用户被禁用返回 403 `DISABLED`。
- 普通部署写操作缺少或错误的 CSRF 令牌返回 403 `CSRF`。

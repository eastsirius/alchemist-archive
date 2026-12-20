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
| 400 | `ARCHIVE_PATH_INVALID` | `errors.archive_path_invalid` | 档案库目录路径无效或不可访问 |
| 400 | `DIRECTORY_UNAVAILABLE` | `errors.directory_unavailable` | 目录选择器请求的目录不存在或无法访问 |
| 400 | `BACKUP_TASK_ARCHIVE_REQUIRED` | `errors.backup_task_archive_required` | 备份任务至少关联一个档案库 |
| 400 | `BACKUP_TASK_SCHEDULE_INVALID` | `errors.backup_task_schedule_invalid` | 备份任务触发配置不合法 |
| 400 | `BACKUP_TASK_STAGE_INVALID` | `errors.backup_task_stage_invalid` | 备份任务阶段配置不合法 |
| 401 | `UNAUTHORIZED` | `errors.unauthorized` | 未登录或会话失效 |
| 401 | `INVALID_CREDENTIALS` | `errors.invalid_credentials` | 用户名或密码错误 |
| 403 | `FORBIDDEN` | `errors.forbidden` | 通用无权限 |
| 403 | `NOT_ADMIN` | `errors.not_admin` | 仅管理员可执行 |
| 403 | `DISABLED` | `errors.disabled` | 账号已被禁用 |
| 403 | `CSRF` | `errors.csrf` | CSRF 校验失败 |
| 404 | `NOT_FOUND` | `errors.not_found` | 资源不存在 |
| 404 | `USER_NOT_FOUND` | `errors.user_not_found` | 用户不存在 |
| 404 | `ARCHIVE_NOT_FOUND` | `errors.archive_not_found` | 档案库不存在 |
| 404 | `ARCHIVE_VERSION_NOT_FOUND` | `errors.archive_version_not_found` | 备份版本不存在 |
| 404 | `ARCHIVE_FILE_NOT_FOUND` | `errors.archive_file_not_found` | 备份中不存在该文件或目录 |
| 404 | `BACKUP_TASK_NOT_FOUND` | `errors.backup_task_not_found` | 备份任务不存在 |
| 404 | `BACKUP_RUN_NOT_FOUND` | `errors.backup_run_not_found` | 备份执行记录不存在 |
| 409 | `USERNAME_EXISTS` | `errors.username_exists` | 用户名已被占用 |
| 409 | `SETUP_REQUIRED` | `errors.setup_required` | 应用尚未初始化 |
| 409 | `SETUP_COMPLETED` | `errors.setup_completed` | 应用已完成初始化 |
| 409 | `ARCHIVE_NAME_EXISTS` | `errors.archive_name_exists` | 档案库名称已存在 |
| 409 | `ARCHIVE_PATH_CONFLICT` | `errors.archive_path_conflict` | 数据目录与全局备份目录或档案库备份目录冲突 |
| 409 | `ARCHIVE_PATH_IMMUTABLE` | `errors.archive_path_immutable` | 档案库已有备份版本，不能修改目录 |
| 409 | `ARCHIVE_BUSY` | `errors.archive_busy` | 档案库正在备份，禁止修改或删除 |
| 409 | `BACKUP_IN_PROGRESS` | `errors.backup_in_progress` | 该档案库已有备份正在执行 |
| 409 | `ARCHIVE_BACKUP_UNAVAILABLE` | `errors.archive_backup_unavailable` | 档案库尚未产生备份版本 |
| 409 | `BACKUP_TASK_NAME_EXISTS` | `errors.backup_task_name_exists` | 备份任务名称已存在 |
| 409 | `BACKUP_TASK_ARCHIVE_CONFLICT` | `errors.backup_task_archive_conflict` | 档案库已被其他启用中的备份任务关联 |
| 429 | `RATE_LIMITED` | `errors.rate_limited` | 登录尝试次数过多 |
| 500 | `BACKUP_FAILED` | `errors.backup_failed` | 备份执行失败 |
| 500 | `INTERNAL` | `errors.internal` | 服务器内部错误 |
| 501 | `NOT_IMPLEMENTED` | `errors.not_implemented` | 功能尚未实现（备份任务占位） |

## 说明

- 普通用户调用管理员接口或档案库写接口，统一返回 `403 NOT_ADMIN`。
- 管理员调用尚未实现的 `POST /api/v1/backup-tasks/{id}/run`，返回 `501 NOT_IMPLEMENTED`。
- 备份记录接口（`/backup-runs*` 与 `/archives/{id}/backup-records`）所有登录用户只读可用。
- 同一档案库同一时间只能属于一个启用状态的备份任务；停用任务允许暂时与其他任务共享档案库。
- 飞牛模式认证失败返回 401；用户被禁用返回 403 `DISABLED`。
- 普通部署写操作缺少或错误的 CSRF 令牌返回 403 `CSRF`。

## 版本删除说明

- `POST /api/v1/archives/{id}/versions/delete` 为异步任务，校验通过返回 `202`。
- 删除执行失败（已自动回滚）不通过 HTTP 同步返回，记录在档案库操作历史 `backup.delete` 日志的 `status=failed` 与 `error_message` 中。
- 删除执行期间再次触发备份、修改/删除档案库或再次删除版本返回 `409 ARCHIVE_BUSY`。

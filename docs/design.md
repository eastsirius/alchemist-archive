# 炼金术师的档案室 · 功能设计方案

- 应用中文名：炼金术师的档案室
- 应用英文名：Alchemist's Archive
- 代码项目名：`alchemist-archive`
- 应用版本：`0.1.0-6`
- 文档状态：已确认

## 一、总体方案

同一份代码支持两种运行形态，通过 `APP_MODE` 切换：

| 形态 | 说明 | 用户来源 | 访问方式 |
|---|---|---|---|
| `standalone` | 普通 B/S 部署（Docker） | 内建本地账号 | 浏览器直连 8080 端口 |
| `fnos` | 飞牛应用（`.fpk` + Docker） | 飞牛系统用户 | 飞牛统一网关 `/app/alchemist-archive` |

业务模型、权限模型与前端界面完全一致，仅认证与部署适配层不同。

- 前端使用 Vue 3 构建为静态文件，通过 `go:embed` 嵌入后端二进制。
- 后端同时注册根路径与 `/app/alchemist-archive` 前缀的 API 路由。
- 数据库仅使用 SQLite，采用纯 Go 驱动，支持 `CGO_ENABLED=0` 构建。

## 二、术语

| 术语 | 说明 |
|---|---|
| 档案库 | 备份数据的归集单元，对应后端资源 `archive` |
| 备份任务 | 备份计划，关联一到多个档案库并触发备份与多阶段版本管理 |
| 备份记录 | 备份任务执行记录与档案库备份创建/删除记录 |
| 飞牛用户 | `auth_source=fnos`，按 `X-Trim-Userid` 识别 |
| 本地用户 | `auth_source=local`，用户名 + 密码登录 |
| 管理员 | `is_platform_admin=true`，拥有全部权限 |
| 普通用户 | `is_platform_admin=false`，业务模块只读 |

## 三、认证与用户体系

### 3.1 普通部署模式

- 首次启动进入初始化页，创建固定用户名 `admin` 的管理员账号（可设置显示名与密码）。
- 关闭自助注册，其他账号由管理员在“用户管理”中创建。
- 用户名 + 密码登录，密码使用 Argon2id 哈希。
- 服务端会话表 + 不透明令牌 Cookie（HttpOnly、SameSite=Lax），`COOKIE_SECURE` 可配置。
- 修改密码后注销本人其他会话。
- 登录失败限流：同一 IP 15 分钟内最多 5 次失败。
- 写操作启用 CSRF 双提交校验。

### 3.2 飞牛应用模式

- 后端只监听 Unix Socket，不开放 TCP 端口，不提供登录页、密码、登出。
- 仅信任飞牛统一网关透传的请求头：
  - `X-Trim-Userid`：稳定用户标识
  - `X-Trim-Username`：用户名
  - `X-Trim-Isadmin`：是否飞牛管理员
- 首次访问按 `external_uid` 自动创建本地用户记录；后续请求同步用户名与管理员标记。
- 飞牛管理员自动成为应用管理员；普通飞牛用户默认为普通用户。
- 飞牛用户的角色由飞牛管理员标记决定，应用内“用户管理”中角色只读。
- 管理员可禁用普通飞牛用户；飞牛管理员不可在应用内禁用。
- 缺失身份请求头返回 401；已禁用用户返回 403。
- 同一飞牛用户名被不同 UID 占用时返回冲突错误并记录日志，不做隐式合并。

### 3.3 用户生命周期

- 本期不提供用户删除，统一使用“禁用”。
- 普通部署模式下，系统始终至少保留一个可用管理员，禁止禁用或降级最后一个管理员，也禁止管理员禁用自己。
- 禁用、角色变更在下一次请求立即生效。

## 四、角色与权限

只有两种角色：管理员与普通用户。

| 能力 | 普通用户 | 管理员 |
|---|---|---|
| 登录、查看概览 | ✓ | ✓ |
| 查看档案库 / 备份任务 / 备份记录 | ✓（全局只读） | ✓ |
| 新建、编辑、删除、执行备份相关操作 | ✗（403） | ✓（框架期 501） |
| 查看、修改系统设置 | ✗（菜单不可见） | ✓ |
| 查看、管理用户 | ✗（菜单不可见） | ✓ |
| 修改本人密码 | ✓（仅普通部署本地账号） | ✓ |
| 退出登录 | ✓（仅普通部署） | ✓ |

实现原则：

- 前端按角色隐藏菜单与操作按钮；后端对全局管理与写操作强制校验。
- 全局配置、用户管理属于管理员专属模块；普通用户直接访问 URL 或 API 均返回 403。
- 业务模块本期只提供查询占位接口；管理员调用写接口返回 501，普通用户返回 403。

## 五、功能模块

| 模块 | 路由 | 可见性 | 框架期内容 |
|---|---|---|---|
| 登录 | `/login` | 未登录 | 仅普通部署；飞牛模式显示网关接入提示 |
| 初始化 | `/setup` | 未初始化 | 仅普通部署；创建初始 `admin` |
| 概览 | `/dashboard` | 全部登录用户 | 应用信息、当前用户、运行模式、版本、统计卡片 |
| 档案库 | `/archives` | 全部登录用户 | 空状态页面；管理员可见新建按钮 |
| 备份任务 | `/tasks` | 全部登录用户 | 备份任务列表；管理员可新建、编辑、删除 |
| 备份记录 | `/runs` | 全部登录用户 | 空状态列表 |
| 系统设置 | `/admin/settings` | 仅管理员 | 可保存的最小全局配置 |
| 用户管理 | `/admin/users` | 仅管理员 | 列表、创建、角色、禁用/启用、重置密码 |
| 个人菜单 | 顶栏弹层 | 全部登录用户 | 账号信息；普通部署可修改密码、退出登录 |
| 404 | 任意未匹配路径 | — | 页面不存在 |

系统设置仅保留以下配置，明确标注为框架预留项：

- `retention_days`：备份记录保存天数（默认 365，范围 1-3650）
- 应用名称固定为“炼金术师的档案室”，不再作为系统设置项。
- 全局备份目录不在系统设置中展示或修改：普通部署通过部署配置 `BACKUP_ROOT` 指定（Compose 中由宿主机目录 `ARCHIVE_BACKUP_DIR` 挂载到 `/backup`）；飞牛模式固定为应用数据目录下的 `backups` 目录（`$DATA_DIR/backups`）。

## 六、前端设计

| 层 | 技术 |
|---|---|
| 框架 | Vue 3 + TypeScript + Vite |
| UI | Element Plus + Element Plus Icons |
| 状态 | Pinia |
| 路由 | Vue Router |
| 国际化 | vue-i18n（首期仅 `zh-CN`） |
| 请求 | Axios |

- 布局：PC 端左侧固定导航 + 顶栏；手机端顶栏 + 抽屉导航。
- 路由守卫：先获取运行模式与初始化状态，再决定跳转初始化页、登录页或应用页。
- 菜单按角色过滤：“系统设置”“用户管理”仅管理员渲染。
- 普通用户页面不渲染写操作按钮；管理员可看到按钮，占位操作提示“功能开发中”。
- 统一请求封装：自动附加 CSRF 头；401 跳登录；403 提示无权限。
- 目录配置：管理员配置档案库本地数据目录时使用目录选择弹窗，由服务端目录浏览接口 `GET /api/v1/admin/fs/dirs` 提供目录列表。
- 使用 `window.__ARCHIVE_BASE__` 与 `<base href>` 兼容飞牛网关子路径。
- 前端构建产物输出至 `internal/webui/dist/`，由后端内嵌。

## 七、后端设计

```text
cmd/server             入口、监听模式、优雅退出
internal/config        配置加载与校验
internal/model         User / Session / AppSetting
internal/database      SQLite 连接
internal/migrations    goose SQL 迁移
internal/auth         Argon2id、令牌、CSRF
internal/store         数据访问
internal/service       认证、用户、设置
internal/httpapi       路由、中间件、响应、静态资源
internal/apperr        业务错误码
internal/i18n          后端错误本地化
internal/webui         go:embed 前端产物
internal/app           依赖装配
```

- 认证中间件按模式二选一：本地会话或飞牛请求头。
- `RequireAdmin` 中间件保护 `/api/v1/admin/*` 与业务写接口。
- 错误响应统一为：

```json
{
  "error": {
    "code": "FORBIDDEN",
    "message": "没有权限执行此操作",
    "message_key": "errors.forbidden"
  }
}
```

- 成功响应直接返回业务对象或列表；分页列表统一 `{ items, total, page, page_size }`。
- 日志使用 `slog`，支持 JSON / 文本格式，不输出密码、令牌、Cookie。

## 八、数据模型

本期仅建立框架所需表，不建备份业务表。

| 表 | 关键字段 |
|---|---|
| `users` | `id`、`auth_source`、`external_uid`、`username`、`display_name`、`password_hash`、`is_platform_admin`、`is_disabled`、`last_login_at`、时间戳 |
| `sessions` | `id`、`user_id`、`token_hash`、`expires_at`、`last_seen_at`、`ip`、`user_agent`、`created_at` |
| `app_settings` | `key`、`value`、`updated_by`、`updated_at` |

约束：

- `users`：`(auth_source, username)` 唯一，`(auth_source, external_uid)` 唯一（非空时）。
- `sessions.token_hash` 唯一，过期会话启动时清理。
- `app_settings.key` 主键。

## 九、接口骨架

公共接口：

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/v1/system/public-info` | 运行模式、是否已初始化、版本、应用名 |
| POST | `/api/v1/setup/admin` | 普通部署首次初始化 |
| POST | `/api/v1/auth/login` | 普通部署登录 |
| GET | `/healthz` | 健康检查 |

登录后接口：

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/v1/me` | 当前用户、角色、模式 |
| POST | `/api/v1/auth/logout` | 普通部署登出 |
| POST | `/api/v1/auth/password` | 修改本人密码（普通部署本地账号） |
| GET | `/api/v1/archives` | 档案库占位列表 |
| GET | `/api/v1/backup-tasks` | 备份任务列表（见第十七章） |
| GET | `/api/v1/backup-runs` | 备份记录列表（见第十八章） |

管理员接口：

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/v1/admin/users` | 用户列表，支持搜索与分页 |
| POST | `/api/v1/admin/users` | 创建本地用户（仅普通部署） |
| PATCH | `/api/v1/admin/users/:id` | 显示名、角色、禁用状态 |
| POST | `/api/v1/admin/users/:id/password` | 管理员重置本地账号密码 |
| GET | `/api/v1/admin/settings` | 读取全局配置 |
| PUT | `/api/v1/admin/settings` | 保存全局配置 |

业务写接口：档案库与备份任务的创建、修改、删除接口普通用户 403、管理员可执行；`POST /api/v1/backup-tasks/:id/run` 仍为占位（501）。

所有路由同时注册根路径与 `/app/alchemist-archive` 前缀。普通部署写接口启用 CSRF；飞牛模式仅监听 Socket，不启用 CSRF。

## 十、部署方案

### 普通部署

- 多阶段 Docker 构建：Node 构建前端 → Go 编译 → Alpine 运行。
- 非 root 用户（UID 10001），`/data` 为数据卷。
- 提供 `deploy/bs/docker-compose.yaml` 与 `.env.example`。

### 飞牛应用

- `manifest` 声明应用名、显示名、版本与启动入口。
- `ui/config` 注册 `gatewayPrefix=/app/alchemist-archive`、`gatewaySocket=app.sock`。
- Docker Compose 使用 `APP_MODE=fnos`，挂载 `TRIM_APPDEST` 与 `TRIM_PKGVAR`。
- 提供安装、配置、升级、卸载生命周期脚本与应用图标。

### 配置项

| 环境变量 | 默认值 | 说明 |
|---|---|---|
| `APP_MODE` | `standalone` | `standalone` / `fnos` |
| `HTTP_ADDR` | `:8080` | 普通部署监听地址 |
| `APP_SOCKET` | `/run/archive/app.sock` | 飞牛模式 Socket |
| `DATA_DIR` | `/data` | 数据根目录 |
| `DB_PATH` | `$DATA_DIR/db/archive.db` | SQLite 路径 |
| `SESSION_TTL` | `168h` | 本地会话有效期 |
| `COOKIE_SECURE` | `false` | HTTPS 部署建议开启 |
| `LOG_LEVEL` / `LOG_FORMAT` | `info` / `json` | 日志配置 |
| `I18N_DEFAULT` | `zh-CN` | 默认语言 |
| `ARCHIVE_CONFIG` | 空 | 可选 YAML 配置文件 |
| `DEV_FNOS_HTTP_ADDR` | 空 | 仅开发调试用 |

## 十一、安全设计

- 普通部署：Argon2id 密码哈希、HttpOnly 会话 Cookie、CSRF 双提交、登录限流。
- 飞牛模式：只监听 Unix Socket；只在 `fnos` 模式下信任 `X-Trim-*` 请求头。
- 管理员接口与业务写接口均在服务端校验角色。
- 禁用用户立即失效；修改密码注销其他会话。
- 日志与错误响应不包含密码、令牌、密钥。

## 十二、测试范围

- 密码哈希与校验、令牌与 CSRF。
- 配置默认值与合法性。
- 普通部署初始化、登录、用户管理、最后一个管理员保护。
- 飞牛用户自动建档、管理员自动授权、用户名冲突、禁用拦截。
- 权限矩阵：普通用户访问管理员接口 403；写接口 403；管理员写接口 501。
- 系统设置读写与校验。

## 十三、本期范围

**包含**

- 双模式认证与部署适配
- 用户管理、角色与权限骨架
- 概览、档案库、备份任务、备份记录页面
- 系统设置最小持久化
- Docker、Compose、飞牛应用包、构建脚本、文档、测试
- 中文 README 重写

**不包含**

- 实际备份引擎（文件扫描、复制、调度、快照、去重、恢复、保留策略）
- 档案库、备份任务、备份记录的数据库表与真实接口
- 通知、告警、多语言、PostgreSQL、对象存储
- 用户删除、自助注册

## 十四、档案库（已实现）

### 14.1 范围

- 档案库增删改查：名称、描述、本地数据目录；备份目录不可手动配置，自动由全局备份目录与档案库 ID 推导
- 本地数据目录通过目录选择弹窗选取（管理员）
- 档案库手动差异备份（后台异步执行）
- 独立 SQLite 档案库备份数据库与版本目录（毫秒时间戳命名）
- 备份管理操作历史（写入档案库备份数据库）
- 档案库页面（PC / 手机自适应，普通用户只读）

暂不包含：历史版本查看与恢复、删除版本、保留策略、定时调度（备份任务与备份记录模块仍为占位）。

### 14.2 存储结构

```text
<data_dir>/                           # 本地数据目录（只读扫描，仅备份普通文件）
<全局备份目录>/                       # 标准部署由 BACKUP_ROOT 配置；飞牛模式固定为 $DATA_DIR/backups
└── <档案库ID>/                       # 档案库备份目录（自动推导，不可配置，下称 <backup_dir>）
    ├── archive.db                    # 档案库备份数据库
    ├── <毫秒时间戳>/                  # 版本目录，时间戳严格递增
    │   ├── <相对路径文件>             # 仅存放该版本新增/修改的文件
    │   └── .archive/archive.db       # 该版本完成时的数据库快照
    └── <毫秒时间戳>.tmp/              # 备份中暂存目录，成功后原子重命名
```

- 备份数据库中的文件路径均为相对 `data_dir` 的相对路径（`/` 分隔），不存绝对路径。
- 未变更、仅权限变更、重命名的文件不复制物理文件，数据库中通过 `content_version` 指向实际存放内容的版本号。
- 隐藏文件正常备份；跳过符号链接、设备/管道等特殊文件；空目录不保留。

### 14.3 数据模型

主库 `archives` 表（`name` 唯一），不保存备份目录字段；档案库备份目录由全局备份目录与档案库 ID 实时推导。

档案库备份数据库（`<backup_dir>/archive.db`）包含：

- `meta(key, value)`
- `versions`：`version_no`、`dir_name`（毫秒时间戳）、`backup_at_ms`、起止时间、差异统计
- `files`：当前最新版本完整文件列表（`rel_path` 唯一、`size`、`file_hash`、`birth_time_ns`、`mtime_ns`、`mode`、`content_version`）
- `file_changes`：逐个版本的文件变更记录（`added` / `modified` / `deleted` / `renamed` / `permission_changed`，记录新旧权限位与内容版本）
- `operation_logs`：备份管理操作历史（`archive.create` / `archive.update` / `backup.create`，含成功与失败，不记录只读操作）

### 14.4 备份流程

1. 加载 `files` 表全部文件到内存，`exists` 置为 `false`。
2. 版本号递增；版本目录名取当前毫秒时间戳并保证严格大于上一版本、不与已有目录冲突；创建暂存目录。
3. 递归扫描 `data_dir`，读取大小、创建时间、最后修改时间、权限位，遍历到的文件 `exists=true`。
4. 变更判定：
   - 上次不存在 → 新增候选（计算 SHA-256 用于重命名匹配）
   - 大小不一致 → 修改
   - 大小一致且创建时间、最后修改时间均一致 → 内容未变更（不计算哈希）
   - 大小一致但时间属性变化 → 计算 SHA-256 与上次比较：一致则内容未变更并刷新时间属性，不一致则修改
   - 权限位变化：内容未变更时记录为 `permission_changed`（不复制文件）；内容修改时合并入 `modified` 并记录新旧权限
5. 遍历后 `exists=false` 的文件为删除候选。
6. 以“大小 + SHA-256”对新增候选与删除候选做一一重命名匹配（同键按路径排序配对）；匹配成功沿用旧 `content_version`，不复制文件。
7. 仅将新增（非重命名）与内容修改的文件复制到暂存目录对应相对路径，保留修改时间与权限位；复制前后校验文件稳定。
8. 单个事务写入所有数据库变更（版本、完整文件列表、本版本逐条变更记录、成功操作日志）。
9. 全部数据库变更提交后，使用 `VACUUM INTO` 在暂存目录的 `.archive/` 下生成数据库快照。
10. 暂存目录原子重命名为正式版本目录，更新主库最近备份信息。
11. 任一步失败：清理暂存目录，若数据库已提交则使用回滚副本恢复，写入失败操作日志（不消耗版本号与时间戳）。应用启动时自动恢复异常中断留下的回滚副本与暂存目录。

### 14.5 接口

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET | `/api/v1/archives` | 登录用户 | 分页列表，支持 `query` |
| GET | `/api/v1/archives/:id` | 登录用户 | 详情 |
| GET | `/api/v1/archives/:id/operations` | 登录用户 | 操作历史分页 |
| POST | `/api/v1/archives` | 管理员 | 新建档案库 |
| PATCH | `/api/v1/archives/:id` | 管理员 | 修改名称、描述；未产生版本时可修改目录 |
| DELETE | `/api/v1/archives/:id?delete_backup_data=` | 管理员 | 删除档案库；可选择是否同时删除备份数据 |
| POST | `/api/v1/archives/:id/backups` | 管理员 | 触发后台差异备份，返回 202 |

新增错误码：`ARCHIVE_NOT_FOUND`、`ARCHIVE_NAME_EXISTS`、`ARCHIVE_PATH_INVALID`、`ARCHIVE_PATH_CONFLICT`、`ARCHIVE_PATH_IMMUTABLE`、`ARCHIVE_BUSY`、`BACKUP_IN_PROGRESS`、`BACKUP_FAILED`、`DIRECTORY_UNAVAILABLE`。

路径规则：`data_dir` 必须为已存在的可读绝对路径目录，且不得与全局备份目录相同或互相嵌套；档案库备份目录固定为 `<全局备份目录>/<档案库ID>`，创建时自动初始化。管理员目录选择使用 `GET /api/v1/admin/fs/dirs?path=`。

## 十五、备份查看（已实现）

### 15.1 范围

- 版本列表与备份详情：类型（手动 `manual` / 计划 `scheduled`）、创建人、创建时间、完成时间、总文件数、总文件体积、物理文件数、物理文件体积及差异统计
- 资源管理器式目录预览：支持当前版本与历史版本切换
- 单文件版本变更历史：沿重命名链路追踪
- 单文件按版本下载
- 普通用户只读可访问全部查看与下载接口

### 15.2 数据口径与字段扩展

- `versions` 新增：`trigger_type`、`operator_id`、`operator_name`、`physical_file_count`、`physical_file_size`
  - 总文件数/体积：该版本完成时源目录文件情况（`total_files` / `total_size`）
  - 物理文件数/体积：该版本实际复制存储的差异文件（新增 + 内容修改，不含重命名/仅权限变更）
  - 创建时间取 `started_at`（与版本目录毫秒时间戳一致），另返回 `finished_at`
- `files` 新增 `storage_path`：文件内容在其 `content_version` 版本目录中的实际存储相对路径；重命名时沿用旧路径，新增/修改时为当前相对路径
- 备份数据库 `schema_version = 2`；应用启动与备份执行前幂等升级旧库：
  - 补齐新增字段
  - 从成功备份操作日志回填创建人，类型默认 `manual`
  - 扫描版本目录（排除 `.archive`）回填物理文件统计
  - `storage_path` 回填为 `rel_path`；历史重命名文件下载时通过内容版本快照按 `content_version + file_hash` 回退定位物理文件
- 旧版本快照数据库缺少 `storage_path` 列时读取回退为 `rel_path`

### 15.3 版本访问

- 每个版本以 `<backup_dir>/<dir_name>/.archive/archive.db` 快照作为文件完整列表来源，只读打开
- 目录结构由快照 `files.rel_path` 推导为虚拟目录（不保留空目录）
- 文件历史基于 `file_changes` 追踪重命名链路：向历史回溯至 `added`，向后追踪修改/权限变更/删除（删除后终止，不跨删除后同路径重新新增）
- 下载定位：快照文件记录 → `content_version` 对应版本目录 → `storage_path` 物理文件；校验路径越界并拒绝符号链接；`http.ServeContent` 输出支持 Range，`Content-Disposition: attachment` 编码中文文件名

### 15.4 接口

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/v1/archives/:id/versions` | 版本分页列表（倒序） |
| GET | `/api/v1/archives/:id/versions/:version` | 版本详情 |
| GET | `/api/v1/archives/:id/versions/:version/files?path=` | 版本目录列表 |
| GET | `/api/v1/archives/:id/files/history?path=&version=` | 文件版本历史 |
| GET | `/api/v1/archives/:id/versions/:version/download?path=` | 文件下载 |

错误码：`ARCHIVE_VERSION_NOT_FOUND`(404)、`ARCHIVE_FILE_NOT_FOUND`(404)、`ARCHIVE_BACKUP_UNAVAILABLE`(409)，非法路径复用 `ARCHIVE_PATH_INVALID`(400)。

### 15.5 前端

- 路由 `/archives/:id/versions`，档案库列表“查看备份”入口（全部用户）
- 版本切换器（标注当前版本/历史版本）、备份详情卡片、资源管理器（面包屑、目录表格/手机卡片、文件下载与版本历史）
- 文件版本历史抽屉：展示变更事件、路径变化、权限变化、按版本下载与在版本中查看

## 十六、备份版本删除（已实现）

### 16.1 范围与语义

- 支持删除版本链中任意版本（最早、中间、最新）及批量删除；批量删除内部按版本号降序逐个执行单版本删除；全部版本删除时走特殊流程
- 中间版本删除时，被剩余更晚版本引用的物理文件迁移到最近后继剩余版本目录的隐藏 `.carried/` 目录，更新主数据库与受影响版本快照中的 `content_version/storage_path`，并同步后继版本物理文件统计；未引用文件随版本目录移除
- 最新版本删除时主数据库 `files` 回退到新的最新版本快照并更新 `meta.current_version`；更早版本快照不受影响
- 全部版本删除：清空主备份数据库 `versions/files/file_changes`，`meta.current_version=0`，保留表结构与 `operation_logs`；移除全部版本目录；成功后清空 `.db-backups` 删除数据库备份；档案库重置为未备份状态（`last_version=0` 等），下次备份从版本 1 开始
- 剩余更晚版本快照同步移除被删版本记录与变更记录并更新文件引用；更早版本快照不做修改
- 被删版本原有 `backup.create` 操作日志保留，另追加 `backup.delete` 日志

### 16.2 删除前数据库备份

- 位置：`<backup_dir>/.db-backups/<操作毫秒时间戳>/`
  - `manifest.json`
  - `archive.db`（主备份数据库一致性副本）
  - `<版本目录>/.archive/archive.db`（涉及变更的版本快照副本：被删除版本及版本号 >= 最小被删版本号的剩余版本）
- 平时保留不自动清理；删除全部版本成功时清空整个 `.db-backups` 目录

### 16.3 执行、回滚与恢复

- 删除为后台异步任务，管理员提交后返回 `202`，档案库视图 `deleting_versions=true`；删除期间与备份、编辑、删除档案库及其他删除互斥
- 执行暂存区 `<backup_dir>/.delete-staging/<操作时间戳>/`：版本目录先移动到 `trash/`，物理文件迁移与目录移动写入 `journal.json`
- 任一步失败或任务取消：关闭连接 → 恢复暂存版本目录 → 按日志移回物理文件 → 从 `.db-backups/<opID>/` 恢复主数据库与受影响快照 → 写入失败操作日志 → 清理暂存
- 应用启动时 `RecoverDeleteStaging` 扫描未完成（`status=running`）的暂存日志并自动回滚

### 16.4 接口

- `POST /api/v1/archives/:id/versions/delete`（仅管理员），请求体 `{"versions":[2,3]}`，返回 `202 {"status":"running"}`
- `Archive` 视图新增 `deleting_versions` 字段
- 操作历史新增 `backup.delete` 类型（`detail` 包含 `deleted_versions`、`remaining_versions`、`all_deleted`、`db_backup_path`）
- 失败结果通过操作日志记录，不在 HTTP 同步返回

### 16.5 前端

- 档案库详情页“版本列表”Tab 管理员可见“删除”与“批量删除版本”（批量选择弹窗）；全部删除时展示特殊警告并二次确认
- 提交后轮询档案库状态直到 `deleting_versions=false`，刷新版本列表与当前浏览状态，并读取最新 `backup.delete` 操作日志提示成功或失败
- 档案库页与档案库详情页在删除期间禁用备份、编辑、删除等相关操作

## 十七、备份任务与多阶段版本管理（已实现）

### 17.1 范围

- “备份任务”即备份计划，用于触发所关联档案库的计划备份，并按多阶段规则清理计划创建的备份版本。
- 一个备份任务关联 1 到多个档案库；同一档案库同一时间只能属于一个启用状态的备份任务（停用任务可共享）。
- 备份任务按顺序逐个处理关联档案库；单个档案库失败或忙碌（正在备份/删除版本）时跳过该档案库，不影响其他档案库。
- 手动备份（`trigger_type=manual`）不受备份任务版本管理影响，清理时始终忽略。

### 17.2 数据模型

主库新增表：

- `backup_tasks`：`name` 唯一；`enabled`、`trigger_type`（`interval`/`daily`/`weekly`/`monthly`）、`interval_minutes`、`start_at`、`time_of_day`（`HH:MM`）、`weekdays`（JSON 数组，ISO 1-7）、`month_days`（JSON 数组，1-31）、`next_run_at`、`last_run_at`、创建/更新审计字段。
- `backup_task_archives`：`(task_id, archive_id)` 联合主键。
- `backup_task_stages`：`task_id`、`position`、`duration_days`、`interval_days`。

阶段规则：

- 任务至少保留一个阶段；第一阶段时长默认 30 天，`interval_days` 固定为 0（不删除版本），不可删除但可修改时长。
- 后续阶段时长与版本间隔均要求 ≥1 天；新增任务未提交阶段时后端默认生成 `[{duration_days:30, interval_days:0}]`。

### 17.3 触发规则

- 所有每日/周/月时间按服务本地时区计算，数据库与接口时间使用 UTC。
- 定时备份：间隔分钟数 ≥1；首次备份时间缺省、为空或早于当前时间时立即执行（`next_run_at=now`）；后续按“首次时间 + N × 间隔分钟”的固定网格推进。
- 每天备份：下一个 `HH:MM`。
- 每周备份：下一个匹配的星期（ISO 1-7）与 `HH:MM`。
- 每月备份：下一个匹配日期（1-31）与 `HH:MM`；当月不存在该日期时取当月最后一天，多个日期映射到同一天合并为一次触发。
- 服务启动时对启用任务重算已过期或空的 `next_run_at`，不补跑停机期间错过的触发。
- 调度循环每秒检查到期任务；到点任务先推进并持久化 `next_run_at`，再启动后台执行。同一任务上次执行未结束时跳过本次触发并记录日志。
- 任务停用时清空 `next_run_at`，停止触发备份与版本清理；重新启用或修改触发配置时重算 `next_run_at`；仅修改名称、描述、档案库或阶段时保持原 `next_run_at`。
- 删除任务只删除任务配置、关联与阶段，不删除已产生的备份版本。

### 17.4 计划备份执行与保留清理

1. 任务到点后加载最新任务、关联档案库和阶段配置，更新 `last_run_at`。
2. 对每个关联档案库：
   - 档案库不存在或处于备份/删除中时跳过。
   - 调用差异备份引擎，写入 `trigger_type=scheduled`、`operator_id=0`、`operator_name=任务名称` 的版本，并更新档案库最近备份状态。
   - 备份尝试结束后（无论成功失败），若档案库不忙碌，则执行计划版本保留清理。
3. 保留清理规则：
   - 仅处理 `trigger_type=scheduled` 的版本，手动版本始终忽略。
   - 以清理时刻 `T` 和版本创建时间（`started_at`）计算版本年龄，按阶段顺序累计天数形成保存区间。
   - 第一阶段全部保留。
   - 后续阶段按 `interval_days` 天划分时间窗口，每个窗口保留最新一个计划版本，其余计划版本删除；不完整窗口仍保留最新一个。
   - 年龄超过所有阶段累计时长的计划版本全部删除。
   - 清理复用现有版本删除流程（物理文件迁移、快照同步、删除前数据库备份、失败回滚与启动恢复）；操作日志操作人显示为任务名称。

### 17.5 接口

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET | `/api/v1/backup-tasks` | 登录用户 | 分页列表，支持 `query` |
| GET | `/api/v1/backup-tasks/:id` | 登录用户 | 任务详情（含关联档案库与阶段） |
| POST | `/api/v1/backup-tasks` | 管理员 | 新建任务 |
| PATCH | `/api/v1/backup-tasks/:id` | 管理员 | 修改任务完整配置 |
| DELETE | `/api/v1/backup-tasks/:id` | 管理员 | 删除任务 |
| POST | `/api/v1/backup-tasks/:id/run` | 管理员 | 占位（501） |

新增错误码：`BACKUP_TASK_NOT_FOUND`(404)、`BACKUP_TASK_NAME_EXISTS`(409)、`BACKUP_TASK_ARCHIVE_CONFLICT`(409)、`BACKUP_TASK_ARCHIVE_REQUIRED`(400)、`BACKUP_TASK_SCHEDULE_INVALID`(400)、`BACKUP_TASK_STAGE_INVALID`(400)。

### 17.6 前端

- `/tasks` 备份任务页面（PC 表格 / 手机卡片，普通用户只读）：
  - 展示名称、描述、触发方式摘要、关联档案库、阶段摘要、启用状态、下次执行、最近执行。
  - 管理员可新建、编辑、删除；删除提示不删除已有备份版本。
- 新建/编辑弹窗采用四步向导：通用配置 -> 备份配置 -> 备份管理配置 -> 确认信息；前 3 步为可编辑配置并逐步校验，确认页只读汇总全部配置后提交。
- 通用配置包含名称、描述、启用状态、关联档案库；备份配置包含四种触发方式动态字段；备份管理配置为阶段编辑器（第一阶段固定不可删除、无间隔；可追加/删除后续阶段）。

## 十八、备份记录（已实现）

### 18.1 两类记录

- **独立备份记录**：对应“备份记录”菜单 `/runs`，记录备份任务每次执行，每次触发生成一条 `backup_runs` 记录，并在其下记录每个关联档案库的执行情况及关联的档案库备份记录快照。
- **档案库备份记录**：复用各档案库备份数据库 `operation_logs` 中 `backup.create`、`backup.delete` 两类操作，覆盖手动操作与计划任务操作，包含成功与失败；不新增主库档案记录表，不回填历史操作日志。

### 18.2 数据模型

主库新增三张表（迁移 `00006_backup_records.sql`）：

- `backup_runs`：`task_id`、`task_name`、`status`（`running`/`success`/`partial_failed`/`failed`）、`started_at`、`finished_at`、`error_message`、`created_at`。
- `backup_run_archives`：`run_id`、`archive_id`、`archive_name`、`position`、`status`（`pending`/`success`/`failed`/`skipped`）、`error_message`。
- `backup_run_archive_records`：`run_id`、`archive_id`、`operation_log_id`、`action`（`backup_create`/`backup_delete`）、`status`、`trigger_type`、`version_no`、`versions_json`、`operator_id`、`operator_name`、`detail_json`、`error_message`、`created_at`。

### 18.3 任务执行记录与关联快照

- 调度器触发任务时创建 `backup_runs`（`running`）并为每个关联档案库创建 `backup_run_archives`（`pending`）。
- 每个档案库执行计划备份与保留清理时传入 `TaskID`、`TaskName`、`TaskRunID`，写入 `backup.create`/`backup.delete` 操作日志 `detail`；捕获本次新增的操作日志并快照到 `backup_run_archive_records`。
- 档案库不存在或忙碌时标记为 `skipped`；备份或清理失败标记为 `failed` 并记录错误。
- 执行结束后汇总状态：全部成功 `success`；部分成功 `partial_failed`；全部失败/跳过或无关联档案库 `failed`。
- 服务启动时将遗留的 `running` 执行记录及 `pending` 关联档案库标记为 `failed`，错误信息“服务异常中断”。
- 任务或档案库删除后，主库执行记录及快照保留。

### 18.4 档案库备份记录

- 操作日志 `detail` 补充 `trigger_type`（`manual`/`scheduled`）及计划任务元数据（`task_id`、`task_name`、`task_run_id`）；旧日志按 `operator_id == 0` 推断计划任务。
- 批量删除版本按一次删除操作记录一条，`versions` 保存删除的版本列表。
- 档案库详情抽屉新增“备份记录”页签展示筛选后的备份创建/删除记录；“操作历史”页签保留现有全部操作历史。

### 18.5 接口

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET | `/api/v1/backup-runs` | 登录用户 | 任务执行记录分页列表，支持 `query`、`status` |
| GET | `/api/v1/backup-runs/:id` | 登录用户 | 执行记录详情，含按档案库分组的备份记录快照 |
| GET | `/api/v1/archives/:id/backup-records` | 登录用户 | 档案库备份创建/删除记录分页列表（复用操作日志） |

新增错误码：`BACKUP_RUN_NOT_FOUND`（404）。

### 18.6 自动清理

- 使用系统设置 `retention_days`（默认 365 天），服务启动时、之后每小时、修改保存天数后立即执行。
- 主库删除早于截止时间的 `backup_runs` 及其 `backup_run_archives`、`backup_run_archive_records`。
- 各档案库备份数据库删除早于截止时间的 `backup.create`/`backup.delete` 操作日志，保留 `archive.create`/`archive.update` 等其他日志，不删除备份版本与文件。
- 删除档案库及备份数据时，该档案库本地操作历史随备份目录移除；已保存的独立备份记录快照仍保留。

### 18.7 前端

- `/runs` 独立备份记录页面：任务名称搜索、状态筛选、分页、运行中自动轮询；详情抽屉按关联档案库分组展示执行状态与备份记录快照。
- 档案库详情抽屉新增“备份记录”页签，展示创建/删除备份记录及触发方式、版本、操作人、结果/错误信息。

## 十九、档案库详情页与独立文件预览（已实现）

### 19.1 路由与页面划分

- `/archives/:id` 档案库详情页（`ArchiveDetailView.vue`），三个主 Tab：
  1. 档案库属性：基础信息、最新版本、备份状态、最新版本统计
  2. 版本列表：版本分页列表、版本统计、文件预览入口、单个/批量删除版本
  3. 备份记录：二级切换“备份记录 / 操作历史”
- `/archives/:id/preview` 独立文件预览页（`ArchivePreviewView.vue`）：
  - 版本切换列表首项为“源目录当前版本”，其后为备份版本列表（支持加载更多）。
  - 无 `version` 查询参数默认展示源目录当前版本；从版本列表进入时通过 `?version=N` 定位备份版本。
  - 备份版本模式支持目录浏览、文件下载、文件版本历史；版本统计与删除操作位于详情页版本列表 Tab。
  - 源目录当前版本支持实时目录浏览、当前文件下载与备份版本历史对比（按最近一次备份版本沿重命名链路追踪；未备份文件返回空历史）。
- `/archives/:id/versions` 重定向至 `/archives/:id/preview`。
- 档案库列表提供并列入口“详情”与“文件预览”。

### 19.2 源目录接口

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET | `/api/v1/archives/:id/source/files?path=` | 登录用户 | 实时浏览源目录（跳过符号链接与特殊文件） |
| GET | `/api/v1/archives/:id/source/download?path=` | 登录用户 | 下载源目录当前文件，支持 Range |
| GET | `/api/v1/archives/:id/source/files/history?path=` | 登录用户 | 源目录当前文件对应的备份版本历史 |

安全规则：仅允许源目录内相对路径，拒绝路径穿越与符号链接；仅允许普通文件与目录。

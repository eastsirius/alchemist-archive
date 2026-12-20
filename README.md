# 炼金术师的档案室

一款支持飞牛 fnOS 应用与普通 Docker 部署两种运行方式的文件备份与管理应用。

- 应用版本：`0.1.0-3`
- 代码项目名：`alchemist-archive`
- 当前状态：已实现双模式认证、用户管理、角色权限、档案库管理（差异备份）与备份任务（备份计划、多阶段版本管理）；备份记录仍为占位模块。

## 功能特性

- 双部署形态：同一份代码、同一个镜像，支持普通 B/S 部署与飞牛应用部署
- 内置用户管理：普通部署使用本地账号体系；飞牛模式按飞牛用户自动建档并绑定
- 两种角色：管理员拥有全部权限；普通用户不可见系统设置与用户管理，业务模块只读
- 权限骨架：后端强制校验管理员身份，普通用户调用管理或写接口返回 403
- 档案库管理：档案库增删改查、后台异步差异备份、毫秒时间戳版本目录、数据库快照与操作历史
- 目录选择：档案库本地数据目录通过弹窗浏览服务端目录选取
- 全局备份目录：备份目录自动按 `<全局备份目录>/<档案库ID>` 分配，标准部署由部署配置指定，飞牛模式位于应用数据目录
- 系统设置：仅保留备份记录保存天数（默认 365 天）
- 备份任务向导：新建/编辑采用“通用配置 → 备份配置 → 备份管理配置 → 确认信息”分步配置
- 备份查看：版本详情（类型/创建人/总文件与物理文件统计）、资源管理器式目录预览、当前与历史版本切换
- 文件版本历史与下载：沿重命名链路查看单个文件变更历史，按版本下载文件
- 版本删除：支持删除任意单个版本或批量删除，自动迁移被后续版本引用的物理文件，删除前备份相关数据库文件，失败自动回滚
- 备份任务：备份计划支持关联多个档案库，支持定时/每天/每周/每月四种触发方式，以及启用/停用与下次执行时间计算
- 多阶段版本管理：按阶段保存计划创建的备份版本，第一阶段不删除版本，后续阶段按版本间隔保留最新版本，超出全部阶段范围后删除；手动备份不受影响
- 差异备份：按大小/时间/SHA-256 判定变更，支持文件重命名识别与权限变更记录
- 页面：概览、档案库管理、备份任务、备份记录（占位）、系统设置、用户管理
- 前端内嵌：Vue 构建产物通过 `go:embed` 嵌入 Go 二进制，单镜像运行
- SQLite 存储：默认数据目录 `/data`，无需额外数据库服务
- 中文界面：前后端均按简体中文组织，预留国际化结构
- 响应式布局：同时适配 PC 与手机浏览器

## 技术栈

| 层 | 技术 |
|---|---|
| 后端 | Go、Gin、GORM、goose、go-i18n |
| 前端 | Vue 3、TypeScript、Vite、Element Plus、Pinia、Vue Router、vue-i18n |
| 数据库 | SQLite（纯 Go 驱动，支持 `CGO_ENABLED=0`） |
| 打包 | 前端静态资源 `go:embed` 进后端二进制；Docker 多阶段构建；`fnpack` 生成 `.fpk` |

## 目录结构

```text
alchemist-archive/
├── cmd/server/              # 后端入口
├── internal/                # 配置、认证、权限、用户、设置、HTTP、迁移
├── web/                     # Vue 3 前端
├── deploy/
│   ├── bs/                  # 普通部署 compose 与环境变量示例
│   └── fnos/                # 飞牛应用包结构
├── scripts/                 # 构建、开发、镜像、fpk 打包、版本校验
├── docs/                    # 设计、部署、接口、错误码文档
├── Dockerfile
├── VERSION                  # 版本单一来源
└── README.md
```

## 快速开始

### 1. 普通部署（Docker Compose）

```bash
cp deploy/bs/.env.example deploy/bs/.env
# 按需修改端口、数据目录、全局备份目录（ARCHIVE_BACKUP_DIR）等配置
docker compose --env-file deploy/bs/.env -f deploy/bs/docker-compose.yaml up -d
```

访问 `http://<主机地址>:8080`，首次进入会要求创建管理员账号（用户名固定为 `admin`）。

使用独立版 Compose 时，可将 `docker compose` 替换为 `docker-compose`。

镜像地址通过 `ARCHIVE_IMAGE` 指定，默认 `ghcr.io/eastsirius/alchemist-archive:0.1.0-3`。

### 2. 普通部署（本地构建）

需要 Go 与 Node.js：

```bash
./scripts/build.sh
DATA_DIR="$(pwd)/.data/dev" BACKUP_ROOT="$(pwd)/.data/dev/backups" HTTP_ADDR=:8080 ./bin/archive
```

访问 `http://127.0.0.1:8080`。

### 3. 飞牛应用

1. 构建镜像并导出 tar：

```bash
./scripts/build-image.sh
```

2. 构建应用包（需要 `fnpack`）：

```bash
./scripts/build-fpk.sh
```

3. 在飞牛设备上加载镜像并安装：

```bash
docker load -i alchemist-archive-0.1.0-3.tar
appcenter-cli install-fpk alchemist-archive-0.1.0-3.fpk
```

应用通过飞牛统一网关访问，入口为 `/app/alchemist-archive`。网关会透传 `X-Trim-Userid`、`X-Trim-Username`、`X-Trim-Isadmin` 请求头，应用据此自动创建或同步飞牛用户。

> 飞牛设备若为 x86_64 架构，构建镜像时请使用 `docker build --platform linux/amd64`，或在 `scripts/build-image.sh` 中补充平台参数。

## 首次使用

### 普通部署

1. 打开应用，进入初始化页。
2. 创建管理员账号：用户名为 `admin`，可设置显示名与密码（至少 8 位）。
3. 登录后在“用户管理”中创建其他本地账号，并设置管理员或普通用户角色。

### 飞牛应用

1. 从飞牛桌面点击“炼金术师的档案室”进入。
2. 飞牛用户首次访问时自动创建本地用户记录。
3. 飞牛管理员自动成为应用管理员；普通飞牛用户默认为普通用户。
4. 飞牛用户的角色与显示名由飞牛系统管理，应用内仅可启用或禁用普通飞牛用户。

## 用户与权限

| 能力 | 普通用户 | 管理员 |
|---|---|---|
| 登录、查看概览 | 允许 | 允许 |
| 查看档案库、备份任务、备份记录 | 允许（只读） | 允许 |
| 档案库新建、编辑、删除、立即备份 | 禁止（403） | 允许（备份目录自动分配） |
| 备份任务管理 | 禁止（403） | 允许 |
| 查看、修改系统设置 | 不可见 | 允许 |
| 查看、管理用户 | 不可见 | 允许 |
| 修改本人密码 | 允许（仅普通部署本地账号） | 允许（仅普通部署本地账号） |
| 退出登录 | 允许（仅普通部署） | 允许（仅普通部署） |

## 配置项

| 环境变量 | 默认值 | 说明 |
|---|---|---|
| `APP_MODE` | `standalone` | `standalone`（普通部署）或 `fnos`（飞牛应用） |
| `HTTP_ADDR` | `:8080` | 普通部署监听地址 |
| `APP_SOCKET` | `/run/archive/app.sock` | 飞牛模式 Unix Socket |
| `DATA_DIR` | `/data` | 数据根目录 |
| `DB_PATH` | `$DATA_DIR/db/archive.db` | SQLite 数据库路径 |
| `BACKUP_ROOT` | `$DATA_DIR/backups` | 全局备份目录；标准部署通过部署配置指定，飞牛模式固定 `$DATA_DIR/backups` |
| `SESSION_TTL` | `168h` | 本地会话有效期 |
| `COOKIE_SECURE` | `false` | HTTPS 部署时建议开启 |
| `LOG_LEVEL` | `info` | 日志级别：`debug` / `info` / `warn` / `error` |
| `LOG_FORMAT` | `json` | 日志格式：`json` / `text` |
| `I18N_DEFAULT` | `zh-CN` | 默认语言 |
| `ARCHIVE_CONFIG` | 空 | 可选 YAML 配置文件路径 |
| `DEV_FNOS_HTTP_ADDR` | 空 | 仅开发调试用，飞牛模式额外监听 TCP |

## 开发

```bash
./scripts/dev.sh
# 前端 http://127.0.0.1:5173
# 后端 http://127.0.0.1:8080
```

开发数据默认写入项目内 `.data/dev`。

## 测试

```bash
go vet ./...
go test ./...

cd web
npm run typecheck
npm run build
```

测试覆盖密码哈希、配置校验、初始化与登录、CSRF、管理员/普通用户权限、飞牛用户自动建档、用户名冲突、禁用拦截、系统设置、档案库管理与差异备份引擎（新增/修改/删除/重命名/权限变更/无变更、版本目录命名、快照、失败回滚与操作日志）、版本详情与目录浏览、文件历史链路与下载、旧数据库结构升级回填、备份版本删除（中间/最新/批量/全部版本、物理文件迁移、删除前数据库备份、失败回滚与启动恢复）、备份任务触发计算与调度执行、多阶段版本保留清理。

## 文档

- [功能设计方案](docs/design.md)
- [部署说明](docs/deployment.md)
- [接口文档](docs/openapi.yaml)
- [业务错误码](docs/api-errors.md)

## 版本说明

应用版本为 `0.1.0-3`，符合飞牛 `fnpack` 的 `x.y.z[-整数]` 格式。`VERSION`、`web/package.json` 与 `deploy/fnos/manifest` 保持一致，可用 `scripts/check-version.sh` 校验。

## 当前范围

已包含：

- 普通部署与飞牛应用两种运行形态
- 本地账号、飞牛用户绑定、管理员/普通用户权限
- 用户管理、系统设置、概览与档案库管理页面
- 全局备份目录与档案库自动备份目录（`<全局备份目录>/<档案库ID>`）
- 备份任务（四种触发方式、关联多档案库、调度与多阶段版本保留管理）
- 档案库备份数据库（SQLite）、版本目录（毫秒时间戳）、快照与操作历史
- 备份版本查看、目录预览、文件版本历史与下载
- Docker、Compose、飞牛应用包、构建脚本与文档

暂未包含：

- 历史版本恢复/回滚
- 备份记录的真实业务实现
- 通知、告警、多语言、PostgreSQL、对象存储
- 用户删除、自助注册

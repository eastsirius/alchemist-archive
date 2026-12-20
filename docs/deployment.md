# 部署说明

本文说明“炼金术师的档案室”的普通部署与飞牛应用部署方式。

## 一、普通部署

### 1. Docker Compose（推荐）

```bash
cp deploy/bs/.env.example deploy/bs/.env
# 按需修改 .env
docker compose --env-file deploy/bs/.env -f deploy/bs/docker-compose.yaml up -d
```

默认端口为 `8080`，数据目录为 `deploy/bs/data`，全局备份目录为 `deploy/bs/backup`（容器内挂载为 `/backup`，可通过 `.env` 中 `ARCHIVE_BACKUP_DIR` 修改）。访问 `http://<主机地址>:8080` 完成初始化。

使用独立版 Compose 时，可将 `docker compose` 替换为 `docker-compose`。

### 2. 本地构建运行

需要 Go 1.26+ 与 Node.js 20+：

```bash
./scripts/build.sh
DATA_DIR="$(pwd)/.data/dev" BACKUP_ROOT="$(pwd)/.data/dev/backups" HTTP_ADDR=:8080 ./bin/archive
```

构建脚本会先执行前端构建，再以 `CGO_ENABLED=0` 编译后端，前端资源已嵌入二进制。

### 3. 环境变量

| 环境变量 | 默认值 | 说明 |
|---|---|---|
| `APP_MODE` | `standalone` | 运行模式 |
| `HTTP_ADDR` | `:8080` | 监听地址 |
| `APP_SOCKET` | `/run/archive/app.sock` | 飞牛模式 Socket |
| `DATA_DIR` | `/data` | 数据根目录 |
| `DB_PATH` | `$DATA_DIR/db/archive.db` | SQLite 路径 |
| `BACKUP_ROOT` | `$DATA_DIR/backups` | 全局备份目录；标准部署可通过部署配置指定，飞牛模式固定为 `$DATA_DIR/backups` |
| `SESSION_TTL` | `168h` | 会话有效期 |
| `COOKIE_SECURE` | `false` | HTTPS 部署时建议开启 |
| `LOG_LEVEL` | `info` | 日志级别 |
| `LOG_FORMAT` | `json` | 日志格式 |
| `I18N_DEFAULT` | `zh-CN` | 默认语言 |
| `ARCHIVE_CONFIG` | 空 | 可选 YAML 配置文件 |
| `DEV_FNOS_HTTP_ADDR` | 空 | 仅开发调试用 |

### 4. 数据持久化

- SQLite 数据库：`$DATA_DIR/db/archive.db`
- 档案库备份数据：`$BACKUP_ROOT/<档案库ID>/`
  - 标准部署 Compose 默认宿主机目录 `deploy/bs/backup`（容器内 `/backup`）
  - 飞牛模式固定为应用数据目录 `$DATA_DIR/backups/<档案库ID>/`，位于 `TRIM_PKGVAR` 数据卷内

备份数据时，停止容器后复制整个 `DATA_DIR` 与 `BACKUP_ROOT` 对应目录即可。

> 升级说明：旧版本按档案库单独配置的备份目录不会自动迁移，升级后统一使用 `<BACKUP_ROOT>/<档案库ID>`；如需保留旧备份数据，请先将旧目录内容移动到对应新路径。

### 5. 健康检查

```bash
curl -fsS http://127.0.0.1:8080/healthz
```

返回 `{"status":"ok","version":"0.1.0-6"}` 表示服务正常。

## 二、飞牛应用部署

### 1. 构建镜像

```bash
./scripts/build-image.sh
```

默认镜像：`ghcr.io/eastsirius/alchemist-archive:0.1.0-6`，同时导出 `bin/alchemist-archive-0.1.0-6.tar`。

飞牛设备通常为 x86_64 架构。若在 ARM 设备上构建，请显式指定平台：

```bash
docker build --platform linux/amd64 -t ghcr.io/eastsirius/alchemist-archive:0.1.0-6 .
```

### 2. 构建应用包

需要安装飞牛 `fnpack`：

```bash
./scripts/build-fpk.sh
```

产物：`dist/alchemist-archive-0.1.0-6.fpk`。

### 3. 安装

```bash
docker load -i bin/alchemist-archive-0.1.0-6.tar
appcenter-cli install-fpk dist/alchemist-archive-0.1.0-6.fpk
```

安装后从飞牛桌面点击“炼金术师的档案室”进入。

### 4. 访问与身份

- 网关入口：`/app/alchemist-archive`
- 网关 Socket：`app.sock`
- 身份请求头：`X-Trim-Userid`、`X-Trim-Username`、`X-Trim-Isadmin`
- 应用只监听 Unix Socket，不开放 TCP 端口
- 全局备份目录固定为应用数据目录下的 `backups`（即 `/data/backups`），位于 `${TRIM_PKGVAR}:/data` 数据卷内
- 飞牛管理员自动成为应用管理员；普通飞牛用户自动建档为普通用户

### 5. 升级与卸载

- 升级：重新构建镜像与 `.fpk`，在飞牛应用中心升级；数据位于 `TRIM_PKGVAR`，不会随应用包覆盖
- 卸载：在飞牛应用中心卸载；如需保留数据，请先复制数据目录

## 三、开发调试

```bash
./scripts/dev.sh
```

- 前端：`http://127.0.0.1:5173`
- 后端：`http://127.0.0.1:8080`
- 数据目录：项目内 `.data/dev`

飞牛模式本地调试：

```bash
APP_MODE=fnos \
APP_SOCKET=/tmp/archive/app.sock \
DEV_FNOS_HTTP_ADDR=127.0.0.1:8081 \
DATA_DIR="$(pwd)/.data/fnos" \
go run ./cmd/server
```

然后带请求头访问：

```bash
curl -H 'X-Trim-Userid: u1' \
     -H 'X-Trim-Username: alice' \
     -H 'X-Trim-Isadmin: false' \
     http://127.0.0.1:8081/api/v1/me
```

## 四、常见问题

### 访问飞牛应用显示 401

确认请求经过飞牛统一网关，且网关透传了 `X-Trim-Userid` 与 `X-Trim-Username`。直接访问 Socket 或缺少请求头会返回 401。

### 普通部署首次访问跳转初始化页

这是预期行为。首次使用需创建管理员账号，用户名固定为 `admin`。

### 飞牛用户无法在应用内修改角色

飞牛用户的角色由 `X-Trim-Isadmin` 决定，应用内只读。请通过飞牛系统管理员设置调整。

### SQLite 数据库无法写入

确认容器用户对 `DATA_DIR` 与 `BACKUP_ROOT` 有写权限。容器以 UID 10001 运行，入口脚本会在 root 启动时自动修正目录属主。

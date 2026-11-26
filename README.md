# Backplane

[![CI](https://github.com/kar1hsu/backplane/actions/workflows/ci.yml/badge.svg)](https://github.com/kar1hsu/backplane/actions/workflows/ci.yml)

简体中文 | [English](README.en-US.md)

Backplane 是一个可以直接用于业务开发的 Go 模块化后台管理框架。所有应用共用一个 Go 模块，在同一台服务器上使用一套 Docker Compose 部署。API 和 Admin 可分别构建和更新。后端使用 Gin、GORM、Casbin 和 JWT，Vue 3 管理页面通过 Go `embed` 打包进 Admin 二进制。

它已经准备好后台项目最常见、也最容易重复造轮子的部分：用户与角色、按钮级 RBAC、权限策略自动同步、运行时系统配置、操作审计、任务队列、文件上传和 Docker 部署。你可以保留这些基础能力，把精力放在自己的业务模块上。

> 管理端提供两套实现：`master` 使用 Element Plus；[`naive-ui`](https://github.com/kar1hsu/backplane/tree/naive-ui) 分支使用 Naive UI。

## 界面预览

### master · Element Plus

| 登录 | 控制台 |
| --- | --- |
| ![Element Plus 登录页](docs/images/login-element-plus.png) | ![Element Plus 控制台](docs/images/admin-element-plus.png) |

<details>
<summary>查看 Element Plus 核心功能页面</summary>

| 用户管理 | 角色管理 |
| --- | --- |
| ![Element Plus 用户管理](docs/images/users-element-plus.png) | ![Element Plus 角色管理](docs/images/roles-element-plus.png) |

| 菜单与按钮权限 | 系统配置 |
| --- | --- |
| ![Element Plus 菜单管理](docs/images/menus-element-plus.png) | ![Element Plus 系统配置](docs/images/settings-element-plus.png) |

![Element Plus 操作日志](docs/images/operation-logs-element-plus.png)

</details>

### naive-ui · Naive UI

Naive UI 重构版位于 [`naive-ui`](https://github.com/kar1hsu/backplane/tree/naive-ui) 分支：

```bash
git switch naive-ui
```

| 登录 | 控制台 |
| --- | --- |
| ![Naive UI 登录页](docs/images/login-naive-ui.png) | ![Naive UI 控制台](docs/images/admin-naive-ui.png) |

<details>
<summary>查看 Naive UI 核心功能页面</summary>

| 用户管理 | 角色管理 |
| --- | --- |
| ![Naive UI 用户管理](docs/images/users-naive-ui.png) | ![Naive UI 角色管理](docs/images/roles-naive-ui.png) |

| 菜单与按钮权限 | 系统配置 |
| --- | --- |
| ![Naive UI 菜单管理](docs/images/menus-naive-ui.png) | ![Naive UI 系统配置](docs/images/settings-naive-ui.png) |

![Naive UI 操作日志](docs/images/operation-logs-naive-ui.png)

</details>

## 核心功能

- **认证与安全**：JWT 登录、Token 黑名单、密码 bcrypt 加密、登录失败限流。
- **RBAC 权限**：Casbin 路由鉴权，支持目录、菜单、按钮三级权限和路径参数匹配。
- **防越权**：每次请求按数据库中启用的角色鉴权，改动即时生效；只有超级管理员能授予超级管理员角色、配置菜单关联的 API；其他管理员只能分配自己拥有的菜单，也不能修改自己的角色与状态。
- **权限自动同步**：角色分配菜单后，根据菜单关联的 API 自动维护 Casbin Policy。
- **系统管理**支持用户、角色、菜单、API 和数据字典管理。字典按分类维护选项的存储值、显示标签、排序和启停状态。
- **操作审计**：记录操作人、模块、请求与响应、执行结果、来源 IP 和耗时，支持检索与清理。
- **系统配置**支持按分组、关键词和启停状态筛选，支持单项和批量编辑。配置键和值类型在创建时确定。Admin 刷新 Redis 中已启用的配置，业务服务按键读取。
- **任务系统**：基于 Asynq 的即时、延迟、唯一任务与 Cron 定时任务。
- **文件上传**：本地文件存储、日期目录、随机文件名、大小与 MIME 双重校验（`/api/upload` 为未鉴权的演示接口，见[开始写业务](#开始写业务)）。
- **交付与部署**：前端嵌入 Go 二进制，支持 MySQL / PostgreSQL 和 Docker Compose。

## 技术栈

| 后端 | 前端 | 基础设施 |
| --- | --- | --- |
| Go · Gin · GORM · Casbin · JWT | Vue 3 · Element Plus · Vite · Pinia | MySQL / PostgreSQL · Redis · Asynq · Docker |

## 3 分钟运行

### Docker Compose

API、Admin 和 Scheduler 各运行一个容器。只有消费队列的 Worker 支持在同一台服务器上扩容，默认一个容器。首次安装或升级时，应用等待一次性任务 `migrate` 成功后启动。

安装 Git 和 Docker 后，执行以下命令完成首次安装。升级时切换到新版本，在 `deploy` 目录执行最后一条命令。

```bash
git clone git@github.com:kar1hsu/backplane.git
cd backplane/deploy

cp .env.example .env
cp ../config/config.yaml.example config.yaml
# 编辑 .env：填写 REDIS_PASSWORD，并把 openssl rand -hex 32 的输出填入 JWT_SECRET
docker compose up -d --build api admin worker scheduler
```

API 默认监听 `8080`，可以访问 [API 健康检查](http://localhost:8080/api/health)。Admin 同时提供 Vue 页面和 `/admin/*` 管理接口，默认发布到 [127.0.0.1:8081](http://127.0.0.1:8081)。宿主机端口由 `.env` 中的 `API_PORT` 和 `ADMIN_PORT` 控制，`ADMIN_BIND_ADDRESS` 控制管理端的监听地址。MySQL、PostgreSQL 和 Redis 的宿主机端口只绑定在本机。

API 和 Admin 共用数据库和 Redis。当前版本已完成迁移且依赖正在运行时，可在 `deploy` 目录选择对应命令更新 API 或 Admin。

```bash
docker compose up -d --build --no-deps api
docker compose up -d --build --no-deps admin
```

如需只构建镜像，可在 `deploy` 目录执行 `docker compose build api` 或 `docker compose build admin`。

`migrate` 按版本执行 MySQL 或 PostgreSQL 的 SQL 脚本，并初始化基础权限、默认配置和超级管理员 `admin`。初始密码取自 `ADMIN_PASSWORD`，留空时可在首次初始化后通过 `docker compose logs migrate` 查看随机密码。登录后请修改密码。

已有数据库可直接运行同一项迁移。原有配置默认启用，迁移保留已有配置值、菜单和角色授权。数据字典入口追加到系统配置所在的菜单分组，初始授予 `admin`，其他角色可在「角色管理」中分配。旧的 `GET /api/configs/public` 已移除。

站点、用户、安全和日志的 12 条内置配置由同一份 SQL 提供。它只补充缺失的键，包括自定义名称、值和历史删除状态在内的已有记录都予以保留。首次安装的菜单、API 和角色绑定也由 SQL 初始化，初始管理员密码在安装时生成或从环境读取，再以 bcrypt 哈希写入。[配置初始数据](apps/migrate/internal/migration/sql/common/data/0003_runtime_settings.sql) · [首次安装 SQL](apps/migrate/internal/migration/sql/common/bootstrap)

从旧版 Compose 升级时，使用原项目名和数据卷，切换前用旧 Compose 文件执行 `docker compose stop server` 释放 `8080`。已有反向代理应将 `/api/*` 发往 API，将 `/admin/*` 和后台页面、静态资源发往 Admin。

### 数据库、Redis 和 CORS 配置

使用已有的数据库或 Redis 时，在 `deploy/.env` 中按需设置以下连接参数。若使用 PostgreSQL，将 `DATABASE_DRIVER` 改为 `postgres`，并将端口改为实际监听端口，例如 `5432`。

```dotenv
DATABASE_DRIVER=mysql
DATABASE_HOST=db.example.internal
DATABASE_PORT=3306
DATABASE_USERNAME=backplane
DATABASE_PASSWORD=replace-with-database-password
DATABASE_DBNAME=backplane
REDIS_HOST=redis.example.internal
REDIS_PORT=6379
REDIS_PASSWORD=replace-with-redis-password
```

如果数据库和 Redis 都已单独运行，在同一台应用服务器的 `deploy` 目录执行以下命令。第一条执行迁移，成功后才启动应用。

```bash
docker compose run --rm --build --no-deps migrate && \
  docker compose up -d --build --no-deps api admin worker scheduler
```

API 和 Admin 在各自的 `internal/middleware/cors.go` 中定义跨域策略。用 `api.cors.allow_origins`、`admin.cors.allow_origins` 分别设置允许的来源，也可在 `.env` 中用 `API_CORS_ALLOW_ORIGINS`、`ADMIN_CORS_ALLOW_ORIGINS` 覆盖，多项用逗号分隔。省略某一端的配置时，该端沿用旧的 `server.allow_origins`。显式空列表或所有来源配置均缺省时允许 `*`。

### Worker 扩容

在 `deploy/.env` 中设置 `WORKER_REPLICAS`，默认值为 `1`。以下示例运行三个 Worker 容器。

```dotenv
WORKER_REPLICAS=3
```

在已经运行的部署中修改副本数后，从 `deploy` 目录执行以下命令，只调整 Worker。

```bash
docker compose up -d --no-deps worker
```

`config.yaml` 中的 `task.concurrency` 控制单个 Worker 容器的并发数。

Compose 将共享的 `app_logs` 卷挂载到 `/app/logs/`。每个 Worker 在 `worker/<容器主机名>/worker.log` 中独立写入和轮转日志。容器重建后，旧目录保留在卷中。原先采集 `/app/logs/worker.log` 的规则应改为匹配 `/app/logs/worker/*/worker.log`。其他应用在 `/app/logs/` 下分别写入 `api.log`、`admin.log`、`scheduler.log` 和 `migrate.log`。

### 本地开发

需要 Go 1.25+、MySQL 8+ 或 PostgreSQL 14+，以及 Redis 6+。构建 Admin 的前端另需 Node.js 20+。

```bash
git clone git@github.com:kar1hsu/backplane.git
cd backplane

cp config/config.yaml.example config/config.yaml
# 填写数据库与 Redis 配置，首次运行或升级时先执行迁移
go run ./apps/migrate
go run ./apps/api
```

启动 Admin 时，在 `config/config.yaml` 中将 `jwt.secret` 设为 `openssl rand -hex 32` 生成的值，在另一个终端从仓库根目录执行以下命令。

```bash
npm ci --prefix web/admin
npm run build --prefix web/admin
go run ./apps/admin
```

Vue 构建产物位于 `web/admin/dist`，Admin 在编译时将其嵌入。此前直接使用 `backplane.AdminDist` 的 Go 代码可以改用 `github.com/kar1hsu/backplane/web/admin` 包的 `admin.Dist()`，从根目录直接读取 `index.html`。

两个 Go 进程分别读取 `server.port` 和 `server.admin_port`。在 `web/admin` 运行 `npm run dev` 时，Vite 将 `/api` 代理到 `8080`，`/admin` 代理到 `8081`。[前端开发入口](http://localhost:5173)

任务消费者和定时调度器按需独立启动：

```bash
go run ./apps/worker
go run ./apps/scheduler
```

本地运行时，各应用分别写入和轮转 `<服务名>.log`，例如 `go run ./apps/worker` 默认写入 `logs/worker.log`。可通过 `log.directory` 或 `LOG_DIRECTORY` 修改本地日志目录。

## 开始写业务

API 和 Admin 从各自的 `main.go` 进入本服务的 `internal/app.Run`。启动代码读取配置，创建日志、数据库连接池和 Redis 客户端，并将依赖交给本服务的路由和处理器。API 提供健康检查和文件上传，Admin 提供 JWT、Casbin、审计、系统配置和数据字典管理。服务收到退出信号后会停止接收新请求，等待进行中的请求结束，再关闭自己的连接。

运行时配置通过 `internal/setting` 读取。例如，上传处理器读取 `site.resource_domain` 生成资源地址。配置和字典的管理接口位于 Admin 的 `/admin/configs` 和 `/admin/dictionaries`。后台编辑时提交记录版本，遇到并发修改会提示重新加载。字典分类与全部子项在同一事务内保存，子项的存储值在分类内唯一并区分大小写。

> [!WARNING]
> `apps/api/internal/router/router.go` 中的 `POST /api/upload` 是演示接口，**没有鉴权**，任何人都能向服务器写入文件。正式部署前请按业务加上鉴权和限流，或直接移除该路由。

一个模块只需要实现 `server.Module`：

```go
type Module interface {
	Name() string
	RegisterRoutes(rg *gin.RouterGroup)
}
```

在 `apps/api/internal/router` 的 `RegisterRoutes` 中添加的接口属于 `/api` 路由组。需要独立路由前缀的模块可以在 `apps/api/main.go` 中一同注册。

```go
if err := app.Run(ctx, *cfgFile, yourmodule.New()); err != nil {
	log.Fatal(err)
}
```

如果新模块需要数据库或 Redis，在 `apps/api/internal/app` 中将本服务已有的连接传给模块构造函数，再将模块传给 `router.New`。

推荐的开发顺序：

1. 在 `apps/api` 或 `apps/admin` 中注册路由，在对应服务的 `internal/handler` 和 `internal/service` 中实现处理器及业务逻辑。
2. 服务专用的查询放在该服务的 `internal/repository`，共用的表模型和查询放在仓库的 `internal/model` 和 `internal/repository`。
3. 在 `apps/migrate/internal/migration/sql` 下追加版本化 SQL。表结构放入 `<数据库>/schema`，升级数据放入 `<数据库>/data` 或 `common/data`。每个阶段从 `0001` 连续编号，共用脚本和方言脚本共用该阶段的序号。用单独一行 `-- +statement` 分隔语句。`backplane_schema_migrations` 记录已执行的文件和校验和，后续变更新增版本。
4. 在管理端添加页面、路由、菜单和权限标识。
5. 为菜单关联 API，角色授权时会自动同步对应的 Casbin Policy。

## 项目结构

仓库级 `internal/` 供多个服务共用。服务自己的 `internal/` 由 Go 限制导入范围，例如只有 `apps/api` 目录及其子目录里的代码能导入 `apps/api/internal` 下的包。[Go 模块目录布局](https://go.dev/doc/modules/layout)

```text
backplane/
├── config/                 # 通用运行配置示例
├── deploy/                 # 共用的 Dockerfile 与 Docker Compose
├── go.mod                  # 全仓共用的 Go 模块
├── go.sum
├── internal/
│   ├── cache/              # Redis 连接与缓存操作
│   ├── config/             # 读取配置文件与环境变量
│   ├── database/           # 数据库连接与事务
│   ├── logging/            # 日志与文件轮转
│   ├── middleware/         # 共用的 HTTP 请求日志和异常恢复
│   ├── model/              # 数据模型
│   ├── password/           # 登录与迁移共用的密码处理
│   ├── repository/         # 共用数据访问
│   ├── response/           # HTTP 响应格式
│   ├── server/             # HTTP 服务和模块注册
│   ├── setting/            # 运行时配置
│   └── task/               # 任务客户端和任务类型
├── web/                    # 按应用组织的前端项目
│   └── admin/              # Vue 3 管理端与 dist 嵌入代码
└── apps/
    ├── admin/
    │   ├── main.go
    │   ├── config/         # Casbin 模型
    │   └── internal/       # 管理路由、鉴权中间件、响应、业务和仓储
    ├── api/
    │   ├── main.go
    │   └── internal/       # 健康检查、上传中间件、响应和存储
    ├── migrate/            # 版本化 SQL 迁移与首次初始化
    ├── scheduler/
    │   ├── main.go
    │   └── internal/       # app 启停调度器，handler 定义定时任务、队列与去重时间
    └── worker/
        ├── main.go
        └── internal/       # app 启停消费者，handler 执行邮件和操作日志清理任务
```

## 质量检查

GitHub Actions 独立构建并测试五个服务，检查 Compose 配置，并在 MySQL 和 PostgreSQL 上分别执行两次迁移。只有 Admin 构建需要 `web/admin` 的前端产物。可在仓库根目录运行以下命令检查前端和 Go 代码。

```bash
npm ci --prefix web/admin
npm run build --prefix web/admin
go test ./web/admin
go test ./...
go vet ./...
golangci-lint run
```

## 致谢

感谢 [Gin](https://gin-gonic.com/)、[GORM](https://gorm.io/)、[Casbin](https://casbin.org/)、[Vue](https://vuejs.org/)、[Element Plus](https://element-plus.org/) 以及 [Naive UI](https://www.naiveui.com/) 等开源项目。`naive-ui` 分支的界面重构建立在 Naive UI 之上。

如果 Backplane 对你有帮助，欢迎在 [GitHub](https://github.com/kar1hsu/backplane) 点一个 Star，也欢迎提交 Issue 和 Pull Request。

# Backplane

[![2.0.0 CI](https://github.com/kar1hsu/backplane/actions/workflows/ci.yml/badge.svg?branch=2.0.0)](https://github.com/kar1hsu/backplane/actions/workflows/ci.yml?query=branch%3A2.0.0)

简体中文 | [English](README.en-US.md)

Backplane 是一个可以直接用于业务开发的 Go 模块化后台管理框架。所有应用共用一个 Go 模块，在同一台服务器上使用一套 Docker Compose 部署。API 和 Admin 可分别构建和更新。后端使用 Gin、GORM、Casbin 和 JWT，Vue 3 管理页面通过 Go `embed` 打包进 Admin 二进制。

它已经准备好后台项目最常见、也最容易重复造轮子的部分：用户与角色、按钮级 RBAC、权限策略自动同步、运行时系统配置、操作审计、任务队列、文件上传和 Docker 部署。你可以保留这些基础能力，把精力放在自己的业务模块上。

本文对应 `2.0.0` 分支，管理端使用 Element Plus。本版重做了系统配置的列表和编辑体验，并新增数据字典管理。[Naive UI 版文档](https://github.com/kar1hsu/backplane/blob/naive-ui/README.md)

## 界面预览

截图基于本版的首次安装数据，另行添加了用于演示的用户、角色、系统配置和字典。

| 登录 | 控制台 |
| --- | --- |
| ![Element Plus 登录页](docs/images/login-element-plus.png) | ![Element Plus 控制台](docs/images/admin-element-plus.png) |

| 系统配置 | 数据字典 |
| --- | --- |
| ![系统配置列表](docs/images/settings-element-plus.png) | ![数据字典列表](docs/images/dictionaries-element-plus.png) |

| 编辑配置 | 管理字典条目 |
| --- | --- |
| ![系统配置编辑抽屉](docs/images/settings-edit-element-plus.png) | ![数据字典条目编辑](docs/images/dictionary-items-element-plus.png) |

<details>
<summary>查看用户、角色、菜单和操作日志</summary>

| 用户管理 | 角色管理 |
| --- | --- |
| ![Element Plus 用户管理](docs/images/users-element-plus.png) | ![Element Plus 角色管理](docs/images/roles-element-plus.png) |

| 菜单与按钮权限 | 操作日志 |
| --- | --- |
| ![Element Plus 菜单管理](docs/images/menus-element-plus.png) | ![Element Plus 操作日志](docs/images/operation-logs-element-plus.png) |

</details>

## 核心功能

- **认证与安全**：JWT 登录、Token 黑名单、密码 bcrypt 加密、登录失败限流。
- **RBAC 权限**：Casbin 路由鉴权，支持目录、菜单、按钮三级权限和路径参数匹配。
- **防越权**：每次请求按数据库中启用的角色鉴权，改动即时生效；只有超级管理员能授予超级管理员角色、配置菜单关联的 API；其他管理员只能分配自己拥有的菜单，也不能修改自己的角色与状态。
- **权限自动同步**：角色分配菜单后，根据菜单关联的 API 自动维护 Casbin Policy。
- **系统管理**支持用户、角色、菜单、API 和数据字典管理。字典按分类维护选项的存储值、显示标签、排序和启停状态。
- **操作审计**：记录操作人、模块、请求与响应、执行结果、来源 IP 和耗时，支持检索与清理。
- **系统配置**支持按分组、关键词和启停状态筛选，支持单项和批量编辑。配置键和值类型在创建时确定。Admin 刷新 Redis 中已启用的配置，业务服务按键读取。
- **任务系统**：Asynq 队列支持即时、延迟和唯一任务，独立调度器按 Cron 计划投递定时任务。
- **文件上传**：本地文件存储、日期目录、随机文件名、大小与 MIME 双重校验。上传演示默认关闭，可按需显式启用。[开始写业务](#开始写业务)
- **交付与部署**：前端嵌入 Go 二进制，支持 MySQL / PostgreSQL 和 Docker Compose。

## 技术栈

| 后端 | 前端 | 基础设施 |
| --- | --- | --- |
| Go · Gin · GORM · Casbin · JWT | Vue 3 · Element Plus · Vite · Pinia | MySQL / PostgreSQL · Redis · Asynq · Docker |

## 3 分钟运行

### Docker Compose

默认使用内置 PostgreSQL 和 Redis。API 和 Admin 各运行一个容器，Worker 和 Scheduler 可在同一台服务器上扩容，默认各一个容器。首次安装或升级时，应用等待一次性任务 `migrate` 成功后启动。

安装 Git 和 Docker 后，执行以下命令完成首次安装。已有仓库可用 `git fetch origin` 和 `git switch 2.0.0` 切换到本版，升级步骤见下文。

```bash
git clone --branch 2.0.0 https://github.com/kar1hsu/backplane.git
cd backplane/deploy

cp .env.example .env
cp ../config/config.yaml.example config.yaml
# 编辑 .env，填写 POSTGRES_PASSWORD 和 REDIS_PASSWORD。用 openssl rand -hex 32 生成 JWT_SECRET。
docker compose up -d --build api admin worker scheduler
```

Admin 默认在 `127.0.0.1:8081` 提供 Vue 后台和 `/admin/*` 管理接口。API 默认使用 `8080`。宿主机端口由 `.env` 中的 `API_PORT` 和 `ADMIN_PORT` 控制，`ADMIN_BIND_ADDRESS` 控制管理端的绑定地址。MySQL、PostgreSQL 和 Redis 的宿主机端口只绑定在本机。[后台登录](http://127.0.0.1:8081/#/login) · [API 健康检查](http://127.0.0.1:8080/api/health)

API 的 `/api/ready` 和 Admin 的 `/admin/ready` 无需登录，会在 2 秒内检查各自的数据库与 Redis 连接池。依赖正常返回 HTTP 200，故障返回 HTTP 503，`data.checks` 分别显示 `database` 和 `redis` 的 `up` / `down`。`/api/health` 可用于检查 API 进程是否响应。Compose 设置了 10 秒启动宽限期，正常运行后每 10 秒执行一次就绪探针，连续失败 3 次标记为 `unhealthy`，恢复后的首次成功会标记为 `healthy`。可用 `docker compose ps` 查看状态，容器健康标记本身不会触发自动重启。

如需使用内置 MySQL，在 `deploy/.env` 中设置 `COMPOSE_FILE=docker-compose.yaml:docker-compose.mysql.yaml` 和 `MYSQL_ROOT_PASSWORD`，然后使用相同的启动命令。该组合需要 Docker Compose 2.24.4 或更高版本。迁移会等待所选的数据库就绪。[Compose 覆盖规则](https://docs.docker.com/reference/compose-file/merge/#replace-value)

API 和 Admin 共用数据库和 Redis。当前版本已完成迁移且依赖正在运行时，可在 `deploy` 目录选择对应命令更新 API 或 Admin。

```bash
docker compose up -d --build --no-deps api
docker compose up -d --build --no-deps admin
```

如需只构建镜像，可在 `deploy` 目录执行 `docker compose build api` 或 `docker compose build admin`。

`migrate` 按版本执行 MySQL 或 PostgreSQL 的 SQL 脚本，并初始化基础权限和超级管理员 `admin`。初始密码取自 `ADMIN_PASSWORD`，留空时可在首次初始化后通过 `docker compose logs migrate` 查看随机密码。登录后请修改密码。

从 `9a900db` 升级时，已发布的建表 SQL 和校验和保持有效。新增 Schema 迁移引入 `dictionary_id` 和外键，独立的数据迁移将可确定映射的旧 `select` 选项转换为字典。原配置值、选项标签、启停状态和 `options` 字段保留，后续可在兼容窗口结束后移除旧字段。字典选项接口按已有配置菜单绑定与有效查看权限补齐授权，自定义菜单和策略继续生效。

升级前备份数据库，保留原 Compose 项目名和数据卷。现有内置 MySQL 部署需先设置 MySQL 的 `COMPOSE_FILE`，以继续使用原库。现有内置 PostgreSQL 部署如果配置了 `docker-compose.postgres.yaml`，从 `.env` 删除这条 `COMPOSE_FILE` 配置即可使用已包含 PostgreSQL 的默认文件。在 `deploy` 目录构建镜像，停止旧版应用写入后执行迁移，成功后启动新版服务。Compose 继续检查迁移退出状态。

首次切换到新的 Scheduler 时，避开配置时区的 `02:00`，确认旧 Scheduler 停止后再启动新 Scheduler。新版从进程启动时刻起调度。

```bash
docker compose build
docker compose stop api admin worker scheduler
docker compose run --rm migrate
docker compose up -d
```

无法唯一映射、超出字典约束或迁移编码已被占用的配置会保留原值，迁移日志会输出配置 ID、键和原因。后台显示「待绑定字典」，可在确认旧选项含义后手动关联。只读配置绑定时必须保留原值；若原值超过字典的 64 字限制或含首尾空白，需要业务确认后单独处理。迁移会跳过已完成的版本，重复运行会保留后续人工修改。

首次安装时，「系统管理」按系统配置、数据字典、操作日志的顺序显示这三个菜单。数据字典管理权限默认授予 `admin` 角色，其他角色可在「角色管理」中分配。旧的 `GET /api/configs/public` 已移除。[字典及权限迁移 SQL](apps/migrate/internal/migration/sql/common/data/0002_dictionary_resources.sql)

新安装的系统配置、数据字典和字典项均为空，可在后台按需创建。创建并启用字符串配置 `site.name` 后，重新加载后台即可使用自定义站点名称。

字典单选配置绑定一个数据字典，只保存选中的字典项值。新增、编辑和批量赋值都从已启用的字典项中选择。停用或移除选项后，原值会标为「已不可选」，可重新选择或停用该配置。

从仍使用 `server` 容器的旧版 Compose 升级时，保留原项目名和数据卷，切换前用旧 Compose 文件执行 `docker compose stop server` 释放 `8080`。已有反向代理应将 `/api/*` 发往 API，将 `/admin/*` 和后台页面、静态资源发往 Admin。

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

### Worker 和 Scheduler 扩容

在 `deploy/.env` 中设置 `WORKER_REPLICAS` 和 `SCHEDULER_REPLICAS`，默认均为 `1`。以下示例在同一台服务器上运行三个 Worker 和两个 Scheduler。

```dotenv
WORKER_REPLICAS=3
SCHEDULER_REPLICAS=2
```

在已经运行的部署中修改副本数后，从 `deploy` 目录执行以下命令。只需调整一个服务时，可只指定该服务名。

```bash
docker compose up -d --no-deps worker scheduler
```

`config.yaml` 中的 `task.concurrency` 控制单个 Worker 容器的并发数。`task.queues` 默认按 `critical`、`default`、`low` 的顺序分配消费权重。

Scheduler 每天按配置时区在 `02:00` 将操作日志清理投到 `low` 队列。共用 Redis 和时区配置的副本对同一任务名和计划时刻使用相同的 Asynq TaskID，Worker 成功处理后保留任务记录 24 小时。Scheduler 每秒检查到期任务，单次入队超时最长 2 秒，失败时用相同 ID 补投，截止时间为计划时刻后 5 分钟。如果到点时所有副本都停机，或全部重启时仍有计划待补投，新进程会跳过这些计划。Worker 仍可按 Asynq 的机制重试，业务处理函数应支持安全重跑。

Compose 将共享的 `app_logs` 卷挂载到 `/app/logs/`。Worker 和 Scheduler 分别在 `worker/<容器主机名>/worker.log` 和 `scheduler/<容器主机名>/scheduler.log` 写入和轮转日志。容器重建后，旧目录保留在卷中。若此前采集固定日志路径，请改为 `/app/logs/worker/*/worker.log` 和 `/app/logs/scheduler/*/scheduler.log`。API、Admin 和 Migrate 的日志仍位于 `/app/logs/` 下。

### 本地开发

安装 Go 1.25+、Node.js 22+ 和 Docker Compose 后，在仓库根目录执行：

```bash
make dev
# 同时启动队列消费和定时调度
make dev DEV_ARGS='--worker --scheduler'
```

该入口准备独立的 PostgreSQL 和 Redis，执行 SQL 迁移，再启动 API、Admin 和 Vite。默认端口如下，可在首次运行生成的 `tmp/dev/.env` 中修改。

| 服务 | 地址或端口 |
| --- | --- |
| Vue 开发入口 | [http://127.0.0.1:5173](http://127.0.0.1:5173/#/login) |
| Admin | `http://127.0.0.1:18081` |
| API | `http://127.0.0.1:18080` |
| PostgreSQL / Redis | `127.0.0.1:25432` / `127.0.0.1:26379` |

首次登录使用 `admin`，初始密码是 `tmp/dev/.env` 中的 `BACKPLANE_DEV_ADMIN_PASSWORD`。配置、日志和上传文件也放在忽略提交的 `tmp/dev/` 下；再次启动保留原配置和数据。Vue 支持热更新，Go 代码修改后需重新运行命令。按 `Ctrl-C` 停止本次启动的应用进程；`make dev-down` 停止开发数据库与 Redis，保留数据卷。开发环境使用 `backplane-dev` Compose 项目，与 `deploy` 的部署数据隔离。

如需手动连接已有数据库，准备 MySQL 8+ 或 PostgreSQL 14+、Redis 6+，然后使用原来的分步流程：

```bash
git clone --branch 2.0.0 https://github.com/kar1hsu/backplane.git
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

API 和 Admin 分别读取 `server.port` 和 `server.admin_port`。本地首次登录使用 `seed.admin_password` 或迁移命令打印的随机密码。在 `web/admin` 运行 `npm run dev` 时，Vite 将 `/api` 代理到 `8080`，`/admin` 代理到 `8081`。[后台登录](http://127.0.0.1:8081/#/login) · [前端开发入口](http://localhost:5173/#/login)

需要处理队列或定时任务时，可从仓库根目录启动相应进程。同时运行 Worker 和 Scheduler 时，请在两个终端分别执行以下命令。

```bash
go run ./apps/worker
go run ./apps/scheduler
```

本地运行时，各应用分别写入和轮转 `<服务名>.log`，例如 `go run ./apps/worker` 默认写入 `logs/worker.log`。可通过 `log.directory` 或 `LOG_DIRECTORY` 修改本地日志目录。

## 开始写业务

API 和 Admin 从各自的 `main.go` 进入本服务的 `internal/app.Run`。启动代码读取配置，创建日志、数据库连接池和 Redis 客户端，并将依赖交给本服务的路由和处理器。API 提供健康检查和可选的上传演示，Admin 提供 JWT、Casbin、审计、系统配置和数据字典管理。服务收到退出信号后会停止接收新请求，等待进行中的请求结束，再关闭自己的连接。

运行时配置通过 `internal/setting` 读取。例如，上传处理器读取 `site.resource_domain` 生成资源地址。配置和字典的管理接口位于 Admin 的 `/admin/configs` 和 `/admin/dictionaries`。后台编辑时提交记录版本，遇到并发修改会提示重新加载。字典分类与全部子项在同一事务内保存，子项的存储值在分类内唯一并区分大小写。

`POST /api/upload` 默认关闭，返回 404。本地试用时可在 YAML 设置 `api.upload.enabled: true`，或设置环境变量 `API_UPLOAD_ENABLED=true` 后启动 API。Compose 会从 `deploy/.env` 读取该变量，留空时使用 YAML 配置。启用后的演示接口无需鉴权，正式业务接入时请添加对应的鉴权和限流。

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

旧选项转换需要保留 JSON 数字的原始精度，使用独立的 `0004_config_dictionaries.go` 数据迁移，与数据 SQL 共用版本序列和事务。其完整源码嵌入迁移程序并记录校验和，发布后同样通过新增版本修正。

### 请求类型与任务运维

前端继续使用 `{ code, message, data }` 响应格式。[api-client.ts](web/admin/src/utils/api-client.ts) 提供 `ApiResponse<T>`、分页类型和统一的 `ApiError`，区分版本冲突、字段校验、无权限、登录过期、网络和服务错误。现有用户、角色、菜单、操作日志、配置和字典请求已补齐类型，页面可在保留输入的同时显示可操作的错误。运行 `npm test --prefix web/admin` 验证响应及错误分类，需要 Node.js 22+。

「任务运维」展示配置中的 Cron 计划和时区、队列积压、等待重试及已归档的失败任务，需要 `ops:task:read` 权限。页面仅提供查询和手动刷新，不提供重试、删除或暂停操作，也不返回任务载荷。下一计划时间按配置计算，不表示 Scheduler 进程正在运行。失败任务查询读取与 Worker 相同的 Redis；Redis 不可用时接口返回 `503`。

## 项目结构

仓库级 `internal/` 供多个服务共用。服务自己的 `internal/` 由 Go 限制导入范围，例如只有 `apps/api` 目录及其子目录里的代码能导入 `apps/api/internal` 下的包。[Go 模块目录布局](https://go.dev/doc/modules/layout)

```text
backplane/
├── Makefile                # 开发环境启动和停止入口
├── scripts/dev             # 本地应用进程和开发依赖管理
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
│   └── task/               # 任务客户端、任务类型和计划定义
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
    │   └── internal/       # app 启停调度器，schedule 调度和补投，handler 注册定时任务
    └── worker/
        ├── main.go
        └── internal/       # app 启停消费者，handler 执行邮件和操作日志清理任务
```

## 质量检查

向 `2.0.0` 或 `master` 推送提交，或向这两个分支发起或更新 PR，都会触发 GitHub Actions CI。工作流独立构建并测试五个服务，检查 Compose 配置，并在 MySQL 和 PostgreSQL 上验证空库安装和带旧数据的 `9a900db` 升级，每种情况连续执行两次新版迁移。Admin 的 HTTP 验收复用生产装配，检查普通角色的允许与拒绝访问、审计入库及 Gin 路由和 `sys_api` 的一致性。调度集成测试使用真实 Redis 验证并发投递、完成后重复投递和次日计划。只有 Admin 构建需要 `web/admin` 的前端产物。可在仓库根目录运行以下命令检查前端和 Go 代码。

```bash
npm ci --prefix web/admin
npm run build --prefix web/admin
go test ./web/admin
npm test --prefix web/admin
go test ./...
go vet ./...
golangci-lint run
```

## 许可证

本项目采用 [MIT 许可证](LICENSE)。许可证文本参考 [Open Source Initiative](https://opensource.org/license/mit)。

## 致谢

感谢 [Gin](https://gin-gonic.com/)、[GORM](https://gorm.io/)、[Casbin](https://casbin.org/)、[Vue](https://vuejs.org/) 和 [Element Plus](https://element-plus.org/) 等开源项目。

如果 Backplane 对你有帮助，欢迎在 [GitHub](https://github.com/kar1hsu/backplane) 点一个 Star，也欢迎提交 Issue 和 Pull Request。

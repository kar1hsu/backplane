# Backplane

[![main CI](https://github.com/kar1hsu/backplane/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/kar1hsu/backplane/actions/workflows/ci.yml?query=branch%3Amain)

简体中文 | [English](README.en-US.md)

**Go 全栈快速开发框架**

Backplane 将 Gin 业务 API、Vue 3 管理后台和异步任务放在同一仓库。管理端内置登录、角色权限、系统配置和审计日志，新项目可以直接从第一个业务模块开始开发。

用 [`make dev`](#本地开发) 启动本地开发环境，用 [Docker Compose](#docker-compose) 在单台服务器上部署。API 和 Admin 共用一个 `go.mod`，可以独立构建和部署。Vue 管理端嵌入 Admin 二进制文件。

[应用分工](#应用分工) · [界面预览](#界面预览) · [开始写业务](#开始写业务) · [项目结构](#项目结构) · [开发和运维命令](#开发和运维命令)

## 应用分工

| 应用 | 用途 | 从这里开始 |
| --- | --- | --- |
| API | 为客户端提供业务接口。内置健康检查和可选的文件上传示例。 | [Gin 路由](apps/api/internal/router/router.go) |
| Admin | 管理用户、角色、菜单、配置和字典，查看日志和任务状态。 | [管理接口](apps/admin/internal/router/router.go) · [Vue 页面](web/admin/src) |
| Scheduler | 按配置时区解析 Cron 计划，将到期任务投递到 Redis 队列。 | [调度计划](internal/task/schedules.go) · [任务注册](apps/scheduler/internal/handler) |
| Worker | 从队列消费任务，执行业务逻辑并记录每次执行结果。 | [任务处理器](apps/worker/internal/handler) |
| Migrate | 启动时执行一次 SQL 迁移，首次安装时初始化权限、系统配置和管理员账号。 | [建表与初始化 SQL](apps/migrate/internal/migration/sql) |

以操作日志清理为例，Scheduler 每天按系统时区在 `02:00` 投递任务，Worker 读取管理端设置的保留天数 `log.operation_retain_days` 并清理过期记录。默认值为 `0`，Worker 会跳过清理。你可以在[任务运维](#控制台与任务运维)查看删除条数或跳过原因。

## 界面预览

截图基于本版的首次安装数据，另行添加了用于演示的用户、角色、系统配置和字典。

| 登录 | 控制台 |
| --- | --- |
| ![Element Plus 登录页](docs/images/login-element-plus.png) | ![Element Plus 控制台](docs/images/admin-element-plus.png) |

| 任务运维 · 无消费者告警 | 最近执行 · 日志清理结果 |
| --- | --- |
| ![任务积压却没有 Worker 监听](docs/images/task-alert-element-plus.png) | ![日志清理实际删除条数和跳过原因](docs/images/task-executions-element-plus.png) |

<details>
<summary>查看更多截图，包括系统配置、数据字典、权限管理和日志</summary>

| 系统配置 | 数据字典 |
| --- | --- |
| ![系统配置列表](docs/images/settings-element-plus.png) | ![数据字典列表](docs/images/dictionaries-element-plus.png) |

| 编辑配置 | 管理字典条目 |
| --- | --- |
| ![系统配置编辑抽屉](docs/images/settings-edit-element-plus.png) | ![数据字典条目编辑](docs/images/dictionary-items-element-plus.png) |

| 批量编辑配置 | 字典变更影响 |
| --- | --- |
| ![批量编辑系统配置](docs/images/settings-batch-element-plus.png) | ![保存前确认受影响的配置](docs/images/dictionary-impact-element-plus.png) |

| 用户管理 | 角色管理 |
| --- | --- |
| ![Element Plus 用户管理](docs/images/users-element-plus.png) | ![Element Plus 角色管理](docs/images/roles-element-plus.png) |

| 用户权限预览 | 分配菜单前的变更对比 |
| --- | --- |
| ![用户权限预览](docs/images/permission-preview-element-plus.png) | ![分配菜单前的变更对比](docs/images/role-changes-element-plus.png) |

| 菜单管理 | 操作日志 |
| --- | --- |
| ![Element Plus 菜单管理](docs/images/menus-element-plus.png) | ![Element Plus 操作日志](docs/images/operation-logs-element-plus.png) |

| 登录日志 | 配置变更详情 |
| --- | --- |
| ![登录与登出记录](docs/images/login-logs-element-plus.png) | ![操作日志中的配置值对比](docs/images/audit-changes-element-plus.png) |

</details>

## 核心功能

- **业务 API** 使用 Gin 路由，支持按模块注册独立的路径前缀。可选的[文件上传示例](#文件上传与访问)按日期存储文件，随机生成文件名，校验大小和 MIME 类型。上传默认关闭，文件读取可以单独启用。
- **管理端认证与授权** 使用 JWT、令牌黑名单、bcrypt 密码哈希和登录失败限流。Casbin 按请求方法和路径校验接口权限，支持路径参数。给角色分配菜单和按钮时，系统会自动同步关联接口的授权。
- **权限管理** 支持按条件筛选用户、复制角色、预览权限和对比分配变更。每次请求都检查当前启用的角色。只有超级管理员能授予超级管理员角色或绑定菜单与 API。普通管理员只能分配自己拥有的菜单，不能修改自己的角色和状态。
- **系统配置与数据字典** 支持按分组、关键词和状态筛选配置，单项或批量编辑。配置键和类型在创建后固定。单选配置引用字典，字典项可设置显示标签、存储值、排序和启停状态。保存字典前可以查看受影响的配置。
- **日志审计** 分开记录登录、登出事件和管理操作，可分别授权查看和导出 CSV。支持按账号、IP、时间、结果和关键词筛选，详情可对比配置、字典和授权的变更。
- **异步任务与定时调度** 使用 Asynq 和 Redis。Worker 和 Scheduler 支持多副本，同一计划按触发时间去重。控制台按权限显示系统状态和队列积压，任务运维页提供在线实例、积压告警、最近执行和失败原因。

## 技术栈

| 后端 | 前端 | 基础设施 |
| --- | --- | --- |
| Go · Gin · GORM · Casbin · JWT | Vue 3 · Element Plus · Vite · Pinia | PostgreSQL / MySQL · Redis · Asynq · Docker Compose |

## 快速开始

本文对应 Backplane 2.0.0。默认分支为 `main`，开发分支为 `2.0.0`。[1.0.0 归档](https://github.com/kar1hsu/backplane/tree/1.0.0) 保留上一版代码和部署文档。**2.0.0 仍在开发中，首次安装请使用空库。** [本地开发](#本地开发)会自动准备独立的 PostgreSQL 和 Redis。

### Docker Compose

默认使用内置 PostgreSQL 和 Redis。API 和 Admin 各运行一个容器，Worker 和 Scheduler 可在同一台服务器上扩容，默认各一个容器。首次安装或升级时，应用等待一次性任务 `migrate` 成功后启动。

常驻容器在进程退出或 Docker 服务重启后会自动恢复，手动停止的容器除外。内置 Redis 开启 AOF，每秒同步到磁盘。已有 Redis 若只使用 RDB 快照，请先按官方流程在线切换到 AOF，再使用新配置重建容器。 [Redis 持久化文档](https://redis.io/docs/latest/management/persistence/)

安装 Git 和 Docker 后，执行以下命令完成首次安装。已有仓库可用 `git fetch origin` 和 `git switch main` 切换到主分支；从旧版切换时，请使用空库初始化，具体说明见下文。

```bash
git clone --branch main https://github.com/kar1hsu/backplane.git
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

`migrate` 按版本执行 MySQL 或 PostgreSQL 的 SQL 脚本，并初始化基础权限和超级管理员 `admin`。初始密码取自 `ADMIN_PASSWORD`，留空时可在首次初始化后通过 `docker compose logs migrate` 查看随机密码。首次登录后，从右上角的「个人中心」修改密码，再用新密码登录。

当前处于开发阶段，SQL 按当前结构直接初始化，不提供旧开发库的兼容升级。每种数据库使用一份 `0001_init.sql` 建表，完整的 API 目录、菜单、按钮和角色绑定统一放在 [权限初始化 SQL](apps/migrate/internal/migration/sql/common/bootstrap/rbac.sql)。数据库记录已执行文件和校验和，重复启动不会覆盖已有账号和业务数据。本版为用户、角色和菜单增加了编辑版本号。用户表还记录最近登录时间和 IP，审计表记录日志分类和字段变更。已执行过旧版 `0001_init.sql` 的开发库会触发校验和检查，请先导出需保留的数据，再使用新的空库。

「系统管理」下的系统配置、数据字典、操作日志、登录日志依次排列。内置管理权限默认授予 `admin` 角色，其他角色可在「角色管理」中分配。

首次安装时，[系统配置初始化 SQL](apps/migrate/internal/migration/sql/common/bootstrap/settings.sql) 与管理员、权限数据一起写入。系统配置列表可直接编辑这 6 项内置设置，备注中说明了各项用途。内置项不可停用或删除，业务配置仍可自行新增。字典和字典项初始为空。已初始化的数据库再次执行 `migrate` 不会补写或覆盖任何设置。

| 分组 | 配置键 | 初始值 |
| --- | --- | --- |
| 站点 | `site.name` | Backplane Admin，修改后重新加载后台生效 |
| 站点 | `site.resource_domain` | 留空，上传时按文件访问规则生成地址 |
| 登录 | `security.login_fail_limit` | 5 次 |
| 登录 | `security.login_lock_minutes` | 15 分钟 |
| 登录 | `security.password_min_length` | 6 个字符 |
| 日志 | `log.operation_retain_days` | 0 天，关闭自动清理 |

列表显示数据库与 Redis 的同步状态。保存后显示「待同步」时，数据已写入数据库，点击该行「同步」或「同步全部缓存」即可。「无法确认」表示本次未能读取缓存。点击「变更记录」按配置键查看仍保留的操作日志。

字典单选配置绑定一个数据字典，只保存选中的字典项值。新增、编辑和批量赋值都从已启用的字典项中选择。停用分类、停用或移除选项、修改存储值时，后台页面会在保存前重新检查引用，并列出受影响的配置。没有配置列表权限时只显示引用数量。确认后原配置值保持不变，已失效的选项会标为「已不可选」，可重新选择或停用该配置。仍有引用的字典无法删除。

确认期间如果受影响的引用发生变化，页面会更新清单并要求再次确认。自建客户端可将字典详情的 `references.version` 作为 `reference_version` 随更新请求提交，没有引用时传空字符串。服务端在保存事务中核对该版本，引用已变化时返回业务码 `409`，字典和选项保持不变。

反向代理将 `/api/*` 和启用的本地文件前缀（默认 `/uploads/*`）发往 API，将 `/admin/*`、后台页面和前端资源发往 Admin。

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
REDIS_DB=0
REDIS_KEY_PREFIX=backplane:
```

使用外部依赖时，从 `deploy` 目录按实际组合准备依赖。

- 仅数据库外置时，执行 `docker compose up -d --wait redis`。
- 仅 Redis 外置时，执行 `docker compose up -d --wait pgsql`。若使用内置 MySQL，配置上文的 MySQL 覆盖文件后执行 `docker compose up -d --wait mysql`。
- 两者都外置时，确认两个外部服务均已就绪。

依赖就绪后执行迁移，成功后启动应用。

```bash
docker compose run --rm --build --no-deps migrate && \
  docker compose up -d --build --no-deps api admin worker scheduler
```

Admin 默认使用编译进二进制的 Casbin 模型。已有配置若填写了旧默认路径 `config/rbac_model.conf`，清空 `casbin.model_path` 即可使用内置模型。需要自定义模型时，指定 Admin 可读的文件路径，容器部署时可将自定义模型挂载到该路径。

API 和 Admin 在各自的 `internal/middleware/cors.go` 中定义跨域策略。用 `api.cors.allow_origins`、`admin.cors.allow_origins` 分别设置允许的来源，也可在 `.env` 中用 `API_CORS_ALLOW_ORIGINS`、`ADMIN_CORS_ALLOW_ORIGINS` 覆盖，多项用逗号分隔。两端配置独立；某一端的列表缺省或显式为空时，该端允许 `*`。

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

同一项目的各服务使用相同的 Redis 库和 `redis.key_prefix`。多个项目共用一个库时，给每个项目设置不同的前缀，例如 `shop:` 和 `billing:`。`task.queues` 始终填写短名，Scheduler 和 Worker 会自动把 `low` 映射到 `shop:low` 或 `billing:low`。Asynq 在各自队列内按任务 ID 去重。任务运维只统计当前前缀的队列和 Worker，页面显示短名。前缀只隔离业务队列，Redis 资源和 Asynq 的全局索引仍然共享。

队列前缀会自动补齐末尾的 `:`，因此 `shop` 和 `shop:` 对应同一组队列。空前缀保留 `low` 等原队列名。自行投递任务时，请通过 `asynq.Queue(task.NewQueueNames(cfg.Redis.KeyPrefix).Physical("low"))` 指定实际队列，`default` 也要显式指定。

**切换队列前缀时**，先停止旧 Scheduler 和其他投递端，让旧 Worker 处理完等待、执行中、延迟和重试的任务，再一起切换 Admin、Worker 和 Scheduler。首次从无前缀队列升级也需要这一步，旧任务不会自动迁移。

Scheduler 每天按配置时区在 `02:00` 将操作日志清理投到 `low` 队列。共用 Redis 库、队列前缀和时区的副本对同一任务名和计划时刻使用相同的 Asynq TaskID，Worker 成功处理后保留任务记录 24 小时。Scheduler 每秒检查到期任务，单次入队超时最长 2 秒，失败时用相同 ID 补投，截止时间为计划时刻后 5 分钟。如果到点时所有副本都停机，或全部重启时仍有计划待补投，新进程会跳过这些计划。Worker 仍可按 Asynq 的机制重试，业务处理函数应支持安全重跑。

Compose 将共享的 `app_logs` 卷挂载到 `/app/logs/`。Worker 和 Scheduler 分别在 `worker/<容器主机名>/worker.log` 和 `scheduler/<容器主机名>/scheduler.log` 写入和轮转日志。容器重建后，旧目录保留在卷中。若此前采集固定日志路径，请改为 `/app/logs/worker/*/worker.log` 和 `/app/logs/scheduler/*/scheduler.log`。API、Admin 和 Migrate 的日志仍位于 `/app/logs/` 下。

### 本地开发

安装 Go 1.25+、Node.js 22.6+ 和 Docker Compose 后，在仓库根目录执行以下命令。

```bash
make dev
```

需要同时启动 Worker 和 Scheduler 时，改用以下命令。

```bash
make dev DEV_ARGS='--worker --scheduler'
```

两种启动方式都会准备独立的 PostgreSQL 和 Redis，执行 SQL 迁移，再启动 API、Admin 和 Vite。默认端口如下，可在首次运行生成的 `tmp/dev/.env` 中修改。

| 服务 | 地址或端口 |
| --- | --- |
| Vue 开发入口 | [http://127.0.0.1:5173](http://127.0.0.1:5173/#/login) |
| Admin | `http://127.0.0.1:18081` |
| API | `http://127.0.0.1:18080` |
| PostgreSQL / Redis | `127.0.0.1:25432` / `127.0.0.1:26379` |

首次登录使用 `admin`，初始密码是 `tmp/dev/.env` 中的 `BACKPLANE_DEV_ADMIN_PASSWORD`。配置、日志和上传文件也放在忽略提交的 `tmp/dev/` 下；再次启动保留原配置和数据。Vue 支持热更新，Go 代码修改后需重新运行命令。按 `Ctrl-C` 停止本次启动的应用进程；`make dev-down` 停止开发数据库与 Redis，保留数据卷。开发环境使用 `backplane-dev` Compose 项目，与 `deploy` 的部署数据隔离。

如需手动连接已有数据库，准备 MySQL 8+ 或 PostgreSQL 14+、Redis 6+，然后使用原来的分步流程：

```bash
git clone --branch main https://github.com/kar1hsu/backplane.git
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

Vue 构建产物位于 `web/admin/dist`，Admin 在编译时将其嵌入。通过 `github.com/kar1hsu/backplane/web/admin` 包的 `admin.Dist()`，从文件系统根目录读取 `index.html`。

API 和 Admin 分别读取 `server.port` 和 `server.admin_port`。本地首次登录使用 `seed.admin_password` 或迁移命令打印的随机密码。在 `web/admin` 运行 `npm run dev` 时，Vite 将 `/api` 和 `/uploads` 代理到 `8080`，`/admin` 代理到 `8081`。[后台登录](http://127.0.0.1:8081/#/login) · [前端开发入口](http://localhost:5173/#/login)

需要处理队列或定时任务时，可从仓库根目录启动相应进程。同时运行 Worker 和 Scheduler 时，请在两个终端分别执行以下命令。

```bash
go run ./apps/worker
go run ./apps/scheduler
```

本地运行时，各应用分别写入和轮转 `<服务名>.log`，例如 `go run ./apps/worker` 默认写入 `logs/worker.log`。可通过 `log.directory` 或 `LOG_DIRECTORY` 修改本地日志目录。

### 开发和运维命令

在仓库根目录运行。使用 `make dev` 的环境时，给诊断、迁移状态、日志和备份命令加上 `MODE=dev`，例如 `make doctor MODE=dev`。这些命令复用 `tmp/dev/` 中的配置，不会启动或重建依赖。

| 命令 | 默认目标 | 用途 |
| --- | --- | --- |
| `make doctor` | 本地配置 | 检查 Go、Node、npm、配置、数据库、Redis 和服务端口。开发模式另查 Compose 和 Vite |
| `make migrate-status` | 本地配置 | 只读核对 SQL 版本、文件名和校验和，空库也不会建表或创建管理员 |
| `make check` | 当前源码 | 按需安装前端依赖，执行前端测试、类型检查和构建，再运行 Go 竞态测试、`go vet` 及已安装的 `golangci-lint` |
| `make logs SERVICE=worker` | Compose | 默认最近 100 行。省略 `SERVICE` 可看所有服务，可加 `TAIL=50 FOLLOW=1` 持续查看 |
| `make backup` | Compose | 将当前 PostgreSQL 或 MySQL 数据库导出到 `backups/*.sql.gz`，可用 `BACKUP_DIR` 修改目录 |

- **本地**使用 `config/config.yaml` 和服务环境变量。诊断和迁移状态可加 `CONFIG=路径`。使用 `make logs MODE=local SERVICE=api` 查看 `logs/`，自定义目录通过 `LOG_DIRECTORY` 指定。
- **Compose**使用 `deploy/.env`。运行 `make doctor MODE=compose` 检查端口映射和两个容器的就绪探针。运行 `make migrate-status MODE=compose` 核对当前迁移镜像内的 SQL。若要核对新源码，在 `deploy/` 先执行 `docker compose build migrate`。
- **迁移状态**每行依次显示数据库、版本、文件名和结果。`applied` 表示一致，`pending` 表示待执行，`mismatch` 表示历史记录有缺口或内容不一致，`newer` 表示库中存在当前程序未包含的版本。只有全部一致才返回 0。此命令不检查初始角色、菜单等业务数据。

备份需要 Bash、gzip 和已运行的数据库。Compose 按需启动一次性客户端，默认使用 PostgreSQL。MySQL 使用上文的 `docker-compose.mysql.yaml`，外部 MySQL 也可单次运行 `COMPOSE_FILE=docker-compose.yaml:docker-compose.mysql.yaml make backup`。成功后生成仅限文件所有者读写的压缩 SQL。备份只包含数据库，上传目录和 Redis 需另行保存。恢复时请先在空库验证，PostgreSQL 使用 `psql`，MySQL 使用 `mysql` 读入解压后的 SQL。

### 文件上传与访问

默认关闭匿名上传和本地文件读取。可在本地用以下命令试用，第二条在另一终端执行。

```bash
API_UPLOAD_ENABLED=true make dev
curl -F file=@docs/images/login-element-plus.png -F folder=examples http://127.0.0.1:18080/api/upload
```

上传成功后可直接打开 `data.full_url`。不传 `folder` 时按应用时区生成日期目录。

| 返回字段 | 含义 |
| --- | --- |
| `path` | 存储内的相对路径，适合保存到业务表 |
| `url` | `storage.public_url` 与 `path` 拼接的地址，默认以 `/uploads/` 开头 |
| `resource_domain` | 系统配置 `site.resource_domain` 中有效的 HTTP(S) 域名，未配置时为空 |
| `full_url` | 已是完整地址时直接使用 `url`。否则优先使用资源域名，缺省使用本次上传请求的协议和主机 |

`api.upload.enabled` 控制 `POST /api/upload`，演示接口无需登录，正式接入时请增加鉴权和限流。`storage.serve_local` 省略时跟随上传开关。只公开已有文件时，设置 `API_UPLOAD_ENABLED=false` 和 `STORAGE_SERVE_LOCAL=true`。API 仅通过 GET 和 HEAD 提供符合存储命名规则及类型白名单的文件，支持分段读取，不展示目录。

Compose 通过 `deploy/.env` 的 `UPLOAD_DIR` 挂载到 `/app/storage/uploads`。可通过 `STORAGE_PUBLIC_URL` 调整公开前缀，开发时给 Vite 传入相同的环境变量。代理终止 HTTPS 时，请将 `site.resource_domain` 设为对外域名，如 `https://cdn.example.com`。若 `storage.public_url` 已是完整 HTTP(S) 地址，由外部服务提供文件，API 不挂载本地路由。文件仍写入本地目录，切换对象存储时可实现 `apps/api/internal/storage.Store` 并在 API 入口注入。

## 开始写业务

### 添加第一个 API

以公开的商品列表为例。在 [API 路由](apps/api/internal/router/router.go) 的 `RegisterRoutes` 中，紧接着 `rg.GET("/ready", healthHandler.Ready)` 添加以下代码。放在上传开关判断之前，关闭上传时也能访问这个接口。

```go
rg.GET("/products", func(c *gin.Context) {
	response.OK(c, []gin.H{{"id": 1, "name": "Notebook"}})
})
```

在仓库根目录运行 `make dev`。如果开发环境已启动，先按 `Ctrl-C` 停止并重新启动，再从另一个终端请求默认的开发端口。

```bash
curl http://127.0.0.1:18080/api/products
```

```json
{"code":0,"message":"success","data":[{"id":1,"name":"Notebook"}]}
```

这个例子只返回固定数据。需要登录的业务接口应在 API 内接入自己的鉴权中间件。Admin 的 JWT 和 Casbin 规则只作用于管理端。

### 接入业务数据和管理页面

1. **定义表和查询。** 在 `apps/migrate/internal/migration/sql/<dialect>/schema/0001_init.sql` 中定义表，SQL 语句之间用单独一行 `-- +statement` 分隔。开发阶段直接维护完整的初始化 SQL。已执行的文件有校验和，修改后请用新的空库验证。共用模型和查询放在 [`internal/model`](internal/model) 和 [`internal/repository`](internal/repository)。
2. **实现接口。** 在 `apps/api/internal` 下按需添加处理器、业务逻辑和数据查询，用数据库查询结果替换示例中的固定列表。将商品上架、下架等管理操作注册到 [Admin 受保护的路由组](apps/admin/internal/router/router.go)，复用鉴权与审计。
3. **添加管理页面。** 在 [`web/admin/src`](web/admin/src) 实现列表与编辑页，注册 [Vue 路由](web/admin/src/router/index.ts)。在 [权限初始化 SQL](apps/migrate/internal/migration/sql/common/bootstrap/rbac.sql) 中登记管理接口、菜单、按钮和关联关系。
4. **验证授权。** 给普通角色分配商品列表菜单，确认该角色能查看列表。再授予上架按钮权限，验证关联接口从拒绝访问变为可用。分配菜单时，系统会同步对应的 Casbin 策略。

### 模块注册与依赖

API 和 Admin 从各自的 `main.go` 进入 `internal/app.Run`，读取配置，初始化日志、数据库连接池和 Redis 客户端，再将依赖传给路由和处理器。退出时先等待进行中的 HTTP 请求结束，再关闭连接。

内置 API 模块使用 `/api` 前缀。需要独立前缀时，实现 [`server.Module`](internal/server/server.go)，在 [`apps/api/main.go`](apps/api/main.go) 调用 `app.Run(ctx, *cfgFile, yourmodule.New())`。`Name()` 返回 `"catalog"` 时，模块的路由组前缀是 `/catalog`。

```go
type Module interface {
	Name() string
	RegisterRoutes(rg *gin.RouterGroup)
}
```

如果模块依赖数据库或 Redis，可以在 [API 启动代码](apps/api/internal/app/app.go) 中将已有连接传给模块构造函数，再将模块传给 `router.New`。

业务服务通过 [`internal/setting`](internal/setting) 按键读取配置。例如，上传处理器读取 `site.resource_domain` 来生成资源地址。Admin 通过 `/admin/configs` 和 `/admin/dictionaries` 管理配置与字典，并将已启用的配置同步到 Redis。后台编辑时提交记录版本，遇到并发修改会提示重新加载。字典分类与全部子项在同一事务内保存，子项的存储值在分类内唯一并区分大小写。

### 用户管理与角色授权

- 在用户管理中按用户名、手机号、角色或状态筛选，查看最近一次成功登录的时间与 IP。编辑资料只提交变更字段。重置密码使用单独的操作，个人中心改密需要当前密码。
- 在菜单管理中可以搜索已注册页面或填写自定义路径。有子项的菜单需先移走子项，才能改为按钮。超级管理员可以在编辑时绑定或移除 API。
- 复制角色时填写新名称和编码。系统在同一事务中创建角色、分配菜单和按钮，并按启用的菜单重新计算权限。直接授权和超级管理员身份不会复制。分配菜单时，确认新增和移除的项目后再保存。
- 角色预览和用户权限预览显示启用角色的导航及按钮。API 规则仅对有查看权限的操作者可见。Casbin 没有记录授权来源，预览中的「菜单匹配」表示方法和路径与菜单关联一致。

自定义管理客户端需同步以下请求字段，响应仍为 `{ code, message, data }`。

| 接口 | 请求约定 |
| --- | --- |
| `PUT /admin/users/:id` | 传入用户的 `revision` 和修改字段。重置密码只传 `revision` 和 `password`。 |
| `GET /admin/profile`、`GET /admin/tasks` | 返回系统时区 `timezone`，用于显示最近登录及任务相关时间。 |
| `PUT /admin/profile`、`PUT /admin/profile/password` | 使用 `GET /admin/profile` 返回的 `revision`，前者更新 `nickname`、`avatar`，后者提交 `old_password`、`new_password`。 |
| `GET /admin/configs?view=overview` | 返回配置列表、缓存状态和残留键数量。通过行内的 `builtin` 标识内置项。省略 `view` 时仍返回数组。 |
| `GET /admin/dictionaries/:id` | 有引用时返回 `references`，配置明细按查看权限返回。 |
| `PUT /admin/configs` | `items` 中每项均需 `id`、`key`、`revision` 和 `value`。缺少 `value`、传入 `null` 或发生版本冲突时整批不写入。允许清空的字段需显式传 `""`。 |
| `POST /admin/roles` | 可选 `menu_ids`。分配非空菜单需同时具备分配菜单的权限。 |
| `GET /admin/roles/:id` | 返回角色、菜单和分配版本 `menu_version`。加上 `?preview=1`，有权查看时同时返回当前生效的 `api_rules`。 |
| `PUT /admin/roles/:id`、`PUT /admin/menus/:id` | 提交编辑时读取的 `revision`，仅修改菜单绑定的 API 时也需要。版本过期返回业务码 `409`。角色分配菜单单独使用 `menu_version`。 |
| `PUT /admin/roles/:id/menus` | 同时提交 `menu_ids` 和打开分配窗口时取得的 `menu_version`。空数组表示清空菜单。若其他人已更改分配，返回业务码 `409` 并保留最新分配。 |

遇到业务码 `409`，请加载最新数据并核对后重新提交。配置写入返回业务码 `0` 和 `data.cache_status=pending` 时，只需调用 `POST /admin/configs/refresh?key=site.name` 同步对应键，省略 `key` 可同步全部。

### 日志与清理

- `GET /admin/operation-logs` 和 `GET /admin/login-logs` 分别查询操作和登录事件。追加 `/:id` 查看详情，追加 `/export/csv` 导出当前筛选范围内的全部摘要。导出需要对应的导出权限，文件不包含请求体、响应体和字段变更内容。
- 日志列表返回系统时区 `timezone`。页面显示、日期快捷选项、筛选和导出都使用该时区，CSV 时间附带 UTC 偏移量。Admin 会先在系统临时目录生成完整 CSV，再发送文件，请为大批量导出预留磁盘空间。导出查询限时 150 秒，响应写入截止时间为导出开始后 175 秒，前端超时为 180 秒。反向代理应至少允许 180 秒。
- `start_time` 和 `end_time` 支持带偏移量的 RFC 3339 时间，也支持系统时区的 `YYYY-MM-DD` 和 `YYYY-MM-DD HH:mm:ss`。结束日期包含当天，结束时间包含指定秒。显式提供小数秒时按精确时刻截止。日期无效或起止颠倒时，列表和导出均返回业务码 `10001`。
- 操作日志可用 `config_key` 精确筛选配置历史。切换后台标签页后返回，仍保留该筛选。配置写入省略原始请求体，密码和可识别的敏感配置值会脱敏。审计记录超过 48 KiB 时，系统保留全部变更键并标记截断的值，实际配置值不受影响。如果连配置键都无法完整记录，整批写入会被拒绝，请分批保存。清空或定时清理操作日志也会移除对应的配置历史，手动清空以开始时的最大操作日志 ID 为界，保留清空期间新增的更大 ID 记录。登录日志单独保留。
- `GET /admin/operation-logs/retention/preview` 按当前数据库配置统计预计删除条数，包括已软删除的操作记录。传入 `?days=30` 仅试算，不修改配置或删除数据。

日志清理使用整数配置 `log.operation_retain_days`，允许 0 至 3650 天。未配置、停用或设为 0 时跳过。Worker 执行前直接读取数据库，读取失败或值无效时返回错误，交由队列重试。

### 请求类型

前端继续使用 `{ code, message, data }` 响应格式。[api-client.ts](web/admin/src/utils/api-client.ts) 提供 `ApiResponse<T>`、分页类型和统一的 `ApiError`，区分版本冲突、字段校验、无权限、登录过期、网络和服务错误。现有用户、角色、菜单、操作日志、配置和字典请求已补齐类型，页面可在保留输入的同时显示可操作的错误。运行 `npm test --prefix web/admin` 验证响应及错误分类，需要 Node.js 22.6+。

### 控制台与任务运维

登录后可在控制台查看当前账号、启用的角色和个人最近登录信息。有对应菜单权限时，可从「运行状态」进入「任务运维」，从「全站最近登录」进入「登录日志」。`GET /admin/dashboard` 按当前角色对各来源接口的访问权限返回数据。无权限的部分会省略，已授权但读取失败的部分列入 `unavailable`，页面会提示暂时无法获取。

| 来源权限 | 控制台内容 |
| --- | --- |
| `system:operlog:list` | 按服务时区统计当天可见的操作总数和失败数 |
| `system:loginlog:list` | 全站最近 5 次登录尝试，包含失败记录，排除登出事件 |
| `ops:task:read` | 数据库、Redis、Worker 和 Scheduler 状态，队列积压、执行中、待重试和归档数量 |

「任务运维」使用 `GET /admin/tasks` 和 `GET /admin/tasks/failures`，需要 `ops:task:read`。进入页面或点击「刷新」会重新读取状态。两个接口均只读，返回结果省略任务载荷。

- **运行概览**按队列显示等待数量和最长等待时间。未暂停的队列中有等待、延迟、聚合或待重试任务，且没有在线 Worker 监听该队列时，会显示「无消费者」。例如 `low` 告警时，检查 Worker 是否在线，以及 `task.queues` 是否包含 `low`。
- **运行实例**展示 Asynq 上报的 Worker 并发上限、监听队列和执行中任务。页头的执行中总数按队列汇总，实例明细来自 Worker 最近一次心跳，可能稍有延迟。Scheduler 启动后每 10 秒上报一次心跳，30 秒未续期即视为离线，正常退出时主动移除。上次成功投递只统计确认入队的任务，其他副本遇到同一任务 ID 时不会改写时间。下次计划按 Cron 和配置时区计算。
- **最近执行**保留 Worker 最近上报的 100 次处理记录，每次重试单独计数。日志清理会显示实际删除条数，未配置、停用或设为 0 时显示具体跳过原因。**失败任务**可按队列查询待重试和归档任务，查看失败原因、重试次数和下次重试时间。

监控记录异步写入 Redis，活动记录和执行列表各自在停止更新 7 天后过期。Redis 故障或上报缓冲区已满时可能缺少记录，任务投递、重试和消费仍由 Asynq 处理。若依赖故障导致后台鉴权不可用，可检查 `GET /admin/ready`。

## 项目结构

仓库级 `internal/` 供多个服务共用。服务自己的 `internal/` 由 Go 限制导入范围，例如只有 `apps/api` 目录及其子目录里的代码能导入 `apps/api/internal` 下的包。[Go 模块目录布局](https://go.dev/doc/modules/layout)

```text
backplane/
├── Makefile                # 开发、检查和运维命令
├── scripts/                # 本地进程、诊断、日志和数据库备份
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
│   └── task/               # 任务类型、计划定义和运行记录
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
        └── internal/       # app 启停消费者，handler 执行操作日志清理任务
```

## 质量检查

向 `main` 或 `2.0.0` 推送提交，或向这两个分支发起或更新 PR，都会触发 GitHub Actions CI。`1.0.0` 归档保留旧版文件，不跟随主分支更新。工作流独立构建并测试五个服务，检查 Compose 配置，并在 MySQL 和 PostgreSQL 上验证空库初始化、连续执行两次迁移和完整权限目录。Admin 的 HTTP 验收复用生产装配，检查普通角色的允许与拒绝访问、审计入库及 Gin 路由和 `sys_api` 的一致性。调度集成测试使用真实 Redis 验证并发投递、完成后重复投递和次日计划。只有 Admin 构建需要 `web/admin` 的前端产物。可在仓库根目录运行以下命令检查前端和 Go 代码。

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

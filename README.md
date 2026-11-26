# Backplane

[![CI](https://github.com/kar1hsu/backplane/actions/workflows/ci.yml/badge.svg)](https://github.com/kar1hsu/backplane/actions/workflows/ci.yml)

简体中文 | [English](README.en-US.md)

Backplane 是一个可以直接用于业务开发的 Go 模块化后台管理框架。API 和 Admin 在同一个 Go 模块中独立构建和部署。后端使用 Gin、GORM、Casbin 和 JWT，Vue 3 管理页面通过 Go `embed` 打包进 Admin 二进制。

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
- **系统管理**：用户、角色、菜单、API 和运行时配置统一管理。
- **操作审计**：记录操作人、模块、请求与响应、执行结果、来源 IP 和耗时，支持检索与清理。
- **配置与缓存**：系统配置持久化到数据库，并通过 Redis 缓存实现多实例即时生效。
- **任务系统**：基于 Asynq 的即时、延迟、唯一任务与 Cron 定时任务。
- **文件上传**：本地文件存储、日期目录、随机文件名、大小与 MIME 双重校验（`/api/upload` 为未鉴权的演示接口，见[开始写业务](#开始写业务)）。
- **交付与部署**：前端嵌入 Go 二进制，支持 MySQL / PostgreSQL 和 Docker Compose。

## 技术栈

| 后端 | 前端 | 基础设施 |
| --- | --- | --- |
| Go · Gin · GORM · Casbin · JWT | Vue 3 · Element Plus · Vite · Pinia | MySQL / PostgreSQL · Redis · Asynq · Docker |

## 3 分钟运行

### Docker Compose

需要提前安装 Git 和 Docker：

```bash
git clone git@github.com:kar1hsu/backplane.git
cd backplane/deploy

cp .env.example .env
cp ../config/config.yaml.example config.yaml
# 编辑 .env：填写 REDIS_PASSWORD，并把 openssl rand -hex 32 的输出填入 JWT_SECRET
docker compose up -d --build
```

API 默认监听 `8080`，可以访问 [API 健康检查](http://localhost:8080/api/health)。Admin 同时提供 Vue 页面和 `/admin/*` 管理接口，默认发布到 [127.0.0.1:8081](http://127.0.0.1:8081)。宿主机端口由 `.env` 中的 `API_PORT` 和 `ADMIN_PORT` 控制，`ADMIN_BIND_ADDRESS` 控制管理端的监听地址。MySQL、PostgreSQL 和 Redis 的宿主机端口只绑定在本机。

首次安装或更新单个服务时，在 `deploy` 目录按需执行其中一条命令。两者共用数据库和 Redis，各自等待 `migrate` 成功后启动。

```bash
docker compose up -d --build api
docker compose up -d --build admin
```

如果数据库已经完成当前版本的迁移，只更新后台页面时可用 `docker compose up -d --build --no-deps admin` 直接替换后台容器。

只构建镜像时，可在仓库根目录按目标运行 `docker build -f deploy/Dockerfile --target api -t backplane-api .` 或 `docker build -f deploy/Dockerfile --target admin -t backplane-admin .`。分机运行这些镜像时，将指向同一数据库和 Redis 的配置挂载到各自的 `/app/config/config.yaml`，在发布流程中先运行一次 `migrate` 目标构建的镜像。

`migrate` 创建或更新数据表，初始化基础权限、默认配置和超级管理员 `admin`。初始密码取自 `ADMIN_PASSWORD`，留空时可在首次初始化后通过 `docker compose logs migrate` 查看随机密码。登录后请修改密码。单独部署 API 只需填写数据库和 Redis 凭据，Admin 另外需要 `JWT_SECRET`。

从旧版 Compose 升级时，使用原项目名和数据卷，切换前用旧 Compose 文件执行 `docker compose stop server` 释放 `8080`。已有反向代理应将 `/api/*` 发往 API，将 `/admin/*` 和后台页面、静态资源发往 Admin。

### 本地开发

需要 Go 1.25+、MySQL 8+ 或 PostgreSQL 14+，以及 Redis 6+。构建 Admin 的前端另需 Node.js 20+。

```bash
git clone git@github.com:kar1hsu/backplane.git
cd backplane

cp config/config.yaml.example config/config.yaml
# 填写数据库与 Redis 配置，首次运行或升级时先执行迁移
go run ./cmd/migrate
LOG_DIRECTORY=logs/api go run ./cmd/api
```

启动 Admin 时，在 `config/config.yaml` 中将 `jwt.secret` 设为 `openssl rand -hex 32` 生成的值，在另一个终端从仓库根目录执行以下命令。

```bash
npm ci --prefix web/admin
npm run build --prefix web/admin
LOG_DIRECTORY=logs/admin go run ./cmd/admin
```

两个 Go 进程分别读取 `server.port` 和 `server.admin_port`。在 `web/admin` 运行 `npm run dev` 时，Vite 将 `/api` 代理到 `8080`，`/admin` 代理到 `8081`。[前端开发入口](http://localhost:5173)

任务消费者和定时调度器按需独立启动：

```bash
go run ./cmd/worker
go run ./cmd/scheduler
```

## 开始写业务

Backplane 按模块注册路由。建议参考 `internal/module/api` 创建自己的业务模块，并保持 Handler、Service、Repository 的职责边界。

> [!WARNING]
> `internal/module/api` 中的 `POST /api/upload` 是演示接口，**没有鉴权**，任何人都能向服务器写入文件。正式部署前请按业务加上鉴权和限流，或直接移除该路由。

一个模块只需要实现 `server.Module`：

```go
type Module interface {
	Name() string
	RegisterRoutes(rg *gin.RouterGroup)
}
```

在对应服务的入口注册模块。例如，业务 API 可以在 `cmd/api/main.go` 中注册。

```go
router := server.NewRouter(api.New(), yourmodule.New())
return server.Serve(app.Cfg.Server.Port, router)
```

推荐的开发顺序：

1. 在 `internal/module/<name>` 中编写路由、Handler 和 Service。
2. 在 `internal/model` 与 `internal/repository` 中补充模型和数据访问逻辑。
3. 将新模型加入迁移，并在需要时补充初始化数据。
4. 在管理端添加页面、路由、菜单和权限标识。
5. 为菜单关联 API，角色授权时会自动同步对应的 Casbin Policy。

## 项目结构

```text
backplane/
├── cmd/                    # api、admin、migrate、worker、scheduler 入口
├── config/                 # 配置示例与 Casbin 模型
├── internal/
│   ├── app/                # 数据库、Redis、Casbin、任务等初始化
│   ├── middleware/         # JWT、RBAC、日志、审计、CORS
│   ├── model/              # 数据模型
│   ├── module/             # admin、api 与业务模块
│   ├── pkg/                # cache、setting、task、storage 等公共能力
│   ├── repository/         # 数据访问层
│   └── server/             # 模块注册与静态资源服务
├── web/admin/              # Vue 3 管理端
├── deploy/                 # Dockerfile 与 Docker Compose
└── embed.go                # 嵌入管理端构建产物
```

## 质量检查

GitHub Actions 会执行以下检查：

```bash
go test ./...
go vet ./...
golangci-lint run
npm run build --prefix web/admin
```

## 致谢

感谢 [Gin](https://gin-gonic.com/)、[GORM](https://gorm.io/)、[Casbin](https://casbin.org/)、[Vue](https://vuejs.org/)、[Element Plus](https://element-plus.org/) 以及 [Naive UI](https://www.naiveui.com/) 等开源项目。`naive-ui` 分支的界面重构建立在 Naive UI 之上。

如果 Backplane 对你有帮助，欢迎在 [GitHub](https://github.com/kar1hsu/backplane) 点一个 Star，也欢迎提交 Issue 和 Pull Request。

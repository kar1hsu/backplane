# Backplane

[![CI](https://github.com/kar1hsu/backplane/actions/workflows/ci.yml/badge.svg)](https://github.com/kar1hsu/backplane/actions/workflows/ci.yml)

English | [简体中文](README.md)

Backplane is a modular Go admin framework. The API and Admin services share a Go module and can be built and deployed independently. The backend uses Gin, GORM, Casbin, and JWT. The Admin binary embeds the Vue 3 panel.

It provides the infrastructure most admin projects repeatedly rebuild: users and roles, button-level RBAC, automatic policy synchronization, runtime settings, operation auditing, task queues, file uploads, and Docker deployment. Keep the foundation and focus on your business modules.

> Two admin interfaces are available: `master` uses Element Plus, while the [`naive-ui`](https://github.com/kar1hsu/backplane/tree/naive-ui) branch uses Naive UI.

## Screenshots

### master · Element Plus

| Login | Dashboard |
| --- | --- |
| ![Element Plus login](docs/images/login-element-plus.png) | ![Element Plus dashboard](docs/images/admin-element-plus.png) |

<details>
<summary>View the Element Plus core pages</summary>

| Users | Roles |
| --- | --- |
| ![Element Plus user management](docs/images/users-element-plus.png) | ![Element Plus role management](docs/images/roles-element-plus.png) |

| Menus and button permissions | Runtime settings |
| --- | --- |
| ![Element Plus menu management](docs/images/menus-element-plus.png) | ![Element Plus runtime settings](docs/images/settings-element-plus.png) |

![Element Plus operation logs](docs/images/operation-logs-element-plus.png)

</details>

### naive-ui · Naive UI

The Naive UI redesign lives on the [`naive-ui`](https://github.com/kar1hsu/backplane/tree/naive-ui) branch:

```bash
git switch naive-ui
```

| Login | Dashboard |
| --- | --- |
| ![Naive UI login](docs/images/login-naive-ui.png) | ![Naive UI dashboard](docs/images/admin-naive-ui.png) |

<details>
<summary>View the Naive UI core pages</summary>

| Users | Roles |
| --- | --- |
| ![Naive UI user management](docs/images/users-naive-ui.png) | ![Naive UI role management](docs/images/roles-naive-ui.png) |

| Menus and button permissions | Runtime settings |
| --- | --- |
| ![Naive UI menu management](docs/images/menus-naive-ui.png) | ![Naive UI runtime settings](docs/images/settings-naive-ui.png) |

![Naive UI operation logs](docs/images/operation-logs-naive-ui.png)

</details>

## Core Features

- **Authentication and security:** JWT sessions, token blacklist, bcrypt password hashing, and login throttling.
- **RBAC:** Casbin route authorization with directory, menu, and button permissions plus path-parameter matching.
- **Privilege guards:** every request is authorized against the user's enabled roles in the database, so changes apply immediately. Only a super admin can grant the super-admin role or bind APIs to menus; other admins can only grant menus they hold and cannot change their own roles or status.
- **Automatic policy sync:** assigning menus to a role maintains the matching Casbin policies from linked APIs.
- **System management:** users, roles, menus, APIs, and runtime settings in one admin panel.
- **Operation auditing:** operator, module, request, response, result, source IP, and latency with search and cleanup.
- **Settings and cache:** database-backed settings with Redis caching for immediate multi-instance updates.
- **Task system:** immediate, delayed, unique, and cron tasks powered by Asynq.
- **File uploads:** local storage, date folders, randomized filenames, size limits, and MIME validation (`/api/upload` is an unauthenticated demo endpoint; see [Build Your Business Module](#build-your-business-module)).
- **Delivery and deployment:** embedded frontend, MySQL / PostgreSQL support, and Docker Compose.

## Tech Stack

| Backend | Frontend | Infrastructure |
| --- | --- | --- |
| Go · Gin · GORM · Casbin · JWT | Vue 3 · Element Plus · Vite · Pinia | MySQL / PostgreSQL · Redis · Asynq · Docker |

## Run in 3 Minutes

### Docker Compose

Install Git and Docker first:

```bash
git clone git@github.com:kar1hsu/backplane.git
cd backplane/deploy

cp .env.example .env
cp ../config/config.yaml.example config.yaml
# Edit .env: set REDIS_PASSWORD, and set JWT_SECRET to the output of openssl rand -hex 32
docker compose up -d --build
```

The API listens on port `8080` by default. Use the [API health endpoint](http://localhost:8080/api/health) to check it. Admin serves the Vue panel and `/admin/*` on [127.0.0.1:8081](http://127.0.0.1:8081). Set `API_PORT` and `ADMIN_PORT` in `.env` to change the published ports. `ADMIN_BIND_ADDRESS` controls the host address for Admin. MySQL, PostgreSQL, and Redis publish their ports on loopback.

To install or update one service, run the corresponding command from `deploy`. Both services use the same database and Redis instance. Each starts after `migrate` exits successfully.

```bash
docker compose up -d --build api
docker compose up -d --build admin
```

For a frontend-only release with the current schema already applied, `docker compose up -d --build --no-deps admin` updates the Admin container directly.

To build just the images from the repository root, use `docker build -f deploy/Dockerfile --target api -t backplane-api .` or `docker build -f deploy/Dockerfile --target admin -t backplane-admin .`. When running these images on separate hosts, mount a configuration pointing to the shared database and Redis at `/app/config/config.yaml` in each container. Run the image built from the `migrate` target once before releasing the applications.

The `migrate` job applies schema updates and seeds permissions, default settings, and the `admin` account. Its initial password comes from `ADMIN_PASSWORD`. If the value is empty, retrieve the generated password with `docker compose logs migrate` after the first migration. Change it after signing in. An API-only deployment needs the database and Redis credentials. Admin also requires `JWT_SECRET`.

To upgrade an existing Compose installation, use the same project name and volumes. Free port `8080` by running `docker compose stop server` with the old Compose file before the cutover. Route `/api/*` to the API and `/admin/*`, admin pages, and frontend assets to Admin in any existing reverse proxy.

### Multi-Host Deployment

Use the same `deploy/docker-compose.yaml` and configuration template on each application host. Create `.env` and `config.yaml` in `deploy` with the copy commands above, then set the following variables in each host's `.env` to connect to the same database and Redis. For PostgreSQL, use `DATABASE_DRIVER=postgres` and set the database port, such as `5432`.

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

Set the same `redis.db` and `redis.key_prefix` in `config.yaml` on each host. Set `JWT_SECRET` on Admin hosts and use the same secret across replicas. `ADMIN_BIND_ADDRESS` defaults to loopback. For a reverse proxy on another host, set it to a host address the proxy can reach.

API and Admin define their CORS policies in their respective `internal/middleware/cors.go` files. Set allowed origins with `api.cors.allow_origins` and `admin.cors.allow_origins`, or override each list in `.env` with `API_CORS_ALLOW_ORIGINS` and `ADMIN_CORS_ALLOW_ORIGINS`. Separate multiple origins with commas. A service without its own setting inherits the legacy `server.allow_origins`. An explicit empty list or no origin settings allows `*`.

For each installation or upgrade, run the migration once from a designated host. After it succeeds, start each service on its assigned host. Run these commands from `deploy`.

```bash
docker compose run --rm --build --no-deps migrate
```

```bash
docker compose up -d --build --no-deps api
docker compose up -d --build --no-deps admin
docker compose up -d --build --no-deps worker
docker compose up -d --build --no-deps scheduler
```

`--no-deps` skips the local database, Redis, and migration dependencies. Run Worker as needed and keep one Scheduler instance across the deployment.

### Local Development

Local development requires Go 1.25+, MySQL 8+ or PostgreSQL 14+, and Redis 6+. Building the Admin frontend also requires Node.js 20+.

```bash
git clone git@github.com:kar1hsu/backplane.git
cd backplane

cp config/config.yaml.example config/config.yaml
# Configure the database and Redis. Run the migration on first install and upgrades.
go run ./services/migrate
go run ./services/api
```

To start Admin, set `jwt.secret` in `config/config.yaml` to the output of `openssl rand -hex 32`. In a second terminal, run the following commands from the repository root.

```bash
npm ci --prefix services/admin/web
npm run build --prefix services/admin/web
go run ./services/admin
```

The Vue build writes to `services/admin/web/dist`, which Admin embeds at compile time. Go code that previously used `backplane.AdminDist` can import `github.com/kar1hsu/backplane/services/admin/web` and use `web.Dist()` to read `index.html` at the filesystem root.

The API reads `server.port` and Admin reads `server.admin_port`. Running `npm run dev` in `services/admin/web` proxies `/api` to port `8080` and `/admin` to port `8081`. [Frontend development server](http://localhost:5173)

Start the task worker and scheduler as separate processes when needed:

```bash
go run ./services/worker
go run ./services/scheduler
```

The services write separate rotating files named `api.log`, `admin.log`, `worker.log`, `scheduler.log`, and `migrate.log`. Local runs use `log.directory` or `LOG_DIRECTORY`, defaulting to `logs/`. Compose mounts the `app_logs` volume at `/app/logs/`. When upgrading, point collectors that follow `app.log` or `<service>/app.log` at `<service>.log` in the log directory.

## Build Your Business Module

API and Admin each enter their own `internal/app.Run` from `main.go`. Each reads its configuration, opens its logger, database pool and Redis client, and passes those dependencies to its routes and handlers. API wires upload storage and public settings queries. Admin wires JWT, Casbin, auditing and settings management. Each application drains its HTTP requests before closing its resources.

API and Admin use the same `sys_config` table. API's private settings repository exposes a read-only public projection. Admin's private repository handles configuration writes. Shared table models live in `internal/model`, and runtime settings reads and the Redis cache format live in `internal/setting`.

> [!WARNING]
> `POST /api/upload` in `services/api/internal/router/router.go` is a demo endpoint with **no authentication**. Anyone can write files to the server. Before deploying for real, add authentication and rate limiting for your use case, or remove the route.

A module only needs to implement `server.Module`:

```go
type Module interface {
	Name() string
	RegisterRoutes(rg *gin.RouterGroup)
}
```

Routes added in `RegisterRoutes` in `services/api/internal/router` belong to the `/api` group. Register modules with their own route prefixes in `services/api/main.go`.

```go
if err := app.Run(ctx, *cfgFile, yourmodule.New()); err != nil {
	log.Fatal(err)
}
```

If a module needs the database or Redis, pass the service's connections to its constructor in `services/api/internal/app` and register the module with `router.New`.

Recommended workflow:

1. Register routes in `services/api` or `services/admin`. Add handlers and business logic under that service's `internal/handler` and `internal/service`.
2. Place service-specific queries in its `internal/repository`. Keep shared table models and queries in the repository-level `internal/model` and `internal/repository`.
3. Include new models in migration and add seed data where needed.
4. Add the admin page, route, menu, and permission identifiers.
5. Link APIs to menus so role assignment can synchronize Casbin policies automatically.

## Project Layout

Multiple services can import the repository-level `internal/` packages. Go limits imports of each service’s own `internal/` packages to that service’s directory tree. For example, only code under `services/api` can import a package from `services/api/internal`. [Go module layout](https://go.dev/doc/modules/layout)

```text
backplane/
├── config/                 # common runtime configuration example
├── deploy/                 # shared Dockerfile and Docker Compose
├── go.mod                  # Go module for the whole repository
├── go.sum
├── internal/
│   ├── cache/              # Redis connections and cache operations
│   ├── config/             # configuration file and environment loading
│   ├── database/           # database connections and transactions
│   ├── logging/            # logging and file rotation
│   ├── middleware/         # common HTTP access logging and panic recovery
│   ├── model/              # data models
│   ├── password/           # password handling for login and migration
│   ├── repository/         # shared data access
│   ├── response/           # HTTP response format
│   ├── server/             # HTTP server and module registration
│   ├── setting/            # runtime settings
│   └── task/               # task client and task types
└── services/
    ├── admin/
    │   ├── main.go
    │   ├── config/         # Casbin model
    │   ├── internal/       # admin routes, auth middleware, responses, business logic and repositories
    │   └── web/            # Vue 3 admin panel and embedded dist
    ├── api/
    │   ├── main.go
    │   └── internal/       # public routes, settings queries, upload middleware, responses and storage
    ├── migrate/            # main.go and internal/migration for schema and seed data
    ├── scheduler/
    │   ├── main.go
    │   └── internal/       # app starts the scheduler, handler defines schedules, queues and deduplication
    └── worker/
        ├── main.go
        └── internal/       # app starts the consumer, handler processes email and audit log cleanup
```

## Quality Checks

GitHub Actions builds and tests each application with only the common packages and that application's sources. CI also checks Compose configuration and the frontend embedded in Admin. Run the frontend and Go checks from the repository root.

```bash
npm ci --prefix services/admin/web
npm run build --prefix services/admin/web
go test ./services/admin/web
go test ./...
go vet ./...
golangci-lint run
```

## Acknowledgements

Thanks to [Gin](https://gin-gonic.com/), [GORM](https://gorm.io/), [Casbin](https://casbin.org/), [Vue](https://vuejs.org/), [Element Plus](https://element-plus.org/), [Naive UI](https://www.naiveui.com/), and the wider open-source community. The `naive-ui` redesign is built on Naive UI.

If Backplane helps you, please consider giving the [GitHub repository](https://github.com/kar1hsu/backplane) a Star. Issues and pull requests are welcome.

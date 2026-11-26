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

### Local Development

Local development requires Go 1.25+, MySQL 8+ or PostgreSQL 14+, and Redis 6+. Building the Admin frontend also requires Node.js 20+.

```bash
git clone git@github.com:kar1hsu/backplane.git
cd backplane

cp config/config.yaml.example config/config.yaml
# Configure the database and Redis. Run the migration on first install and upgrades.
go run ./cmd/migrate
LOG_DIRECTORY=logs/api go run ./cmd/api
```

To start Admin, set `jwt.secret` in `config/config.yaml` to the output of `openssl rand -hex 32`. In a second terminal, run the following commands from the repository root.

```bash
npm ci --prefix web/admin
npm run build --prefix web/admin
LOG_DIRECTORY=logs/admin go run ./cmd/admin
```

The API reads `server.port` and Admin reads `server.admin_port`. Running `npm run dev` in `web/admin` proxies `/api` to port `8080` and `/admin` to port `8081`. [Frontend development server](http://localhost:5173)

Start the task worker and scheduler as separate processes when needed:

```bash
go run ./cmd/worker
go run ./cmd/scheduler
```

## Build Your Business Module

Backplane registers routes by module. Use `internal/module/api` as the starting point for a business module, keeping Handler, Service, and Repository responsibilities separate.

> [!WARNING]
> `POST /api/upload` in `internal/module/api` is a demo endpoint with **no authentication**. Anyone can write files to the server. Before deploying for real, add authentication and rate limiting for your use case, or remove the route.

A module only needs to implement `server.Module`:

```go
type Module interface {
	Name() string
	RegisterRoutes(rg *gin.RouterGroup)
}
```

Register a module in the entry point for its service. For example, register a business API in `cmd/api/main.go`.

```go
router := server.NewRouter(api.New(), yourmodule.New())
return server.Serve(app.Cfg.Server.Port, router)
```

Recommended workflow:

1. Add routes, handlers, and services under `internal/module/<name>`.
2. Add models and data access under `internal/model` and `internal/repository`.
3. Include new models in migration and add seed data where needed.
4. Add the admin page, route, menu, and permission identifiers.
5. Link APIs to menus so role assignment can synchronize Casbin policies automatically.

## Project Layout

```text
backplane/
├── cmd/                    # api, admin, migrate, worker, and scheduler entry points
├── config/                 # config example and Casbin model
├── internal/
│   ├── app/                # database, Redis, Casbin, and task initialization
│   ├── middleware/         # JWT, RBAC, logging, auditing, and CORS
│   ├── model/              # data models
│   ├── module/             # admin, api, and business modules
│   ├── pkg/                # cache, setting, task, storage, and shared packages
│   ├── repository/         # data access
│   └── server/             # module registration and static file serving
├── web/admin/              # Vue 3 admin panel
├── deploy/                 # Dockerfile and Docker Compose
└── embed.go                # embedded admin build output
```

## Quality Checks

GitHub Actions runs:

```bash
go test ./...
go vet ./...
golangci-lint run
npm run build --prefix web/admin
```

## Acknowledgements

Thanks to [Gin](https://gin-gonic.com/), [GORM](https://gorm.io/), [Casbin](https://casbin.org/), [Vue](https://vuejs.org/), [Element Plus](https://element-plus.org/), [Naive UI](https://www.naiveui.com/), and the wider open-source community. The `naive-ui` redesign is built on Naive UI.

If Backplane helps you, please consider giving the [GitHub repository](https://github.com/kar1hsu/backplane) a Star. Issues and pull requests are welcome.

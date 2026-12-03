# Backplane

[![2.0.0 CI](https://github.com/kar1hsu/backplane/actions/workflows/ci.yml/badge.svg?branch=2.0.0)](https://github.com/kar1hsu/backplane/actions/workflows/ci.yml?query=branch%3A2.0.0)

English | [简体中文](README.md)

Backplane is a modular Go admin framework. All applications share one Go module and run on a single server under one Docker Compose project. You can build and update API and Admin separately. The backend uses Gin, GORM, Casbin, and JWT. The Admin binary embeds the Vue 3 panel.

It provides the infrastructure most admin projects repeatedly rebuild: users and roles, button-level RBAC, automatic policy synchronization, runtime settings, operation auditing, task queues, file uploads, and Docker deployment. Keep the foundation and focus on your business modules.

This guide covers the `2.0.0` branch and its Element Plus admin panel. This version redesigns the runtime settings list and editor and adds data dictionary management. [Naive UI documentation](https://github.com/kar1hsu/backplane/blob/naive-ui/README.en-US.md)

## Screenshots

The screenshots show a fresh installation with sample users, roles, settings, and dictionaries added for demonstration.

| Login | Dashboard |
| --- | --- |
| ![Element Plus login](docs/images/login-element-plus.png) | ![Element Plus dashboard](docs/images/admin-element-plus.png) |

| Runtime settings | Data dictionaries |
| --- | --- |
| ![Runtime settings list](docs/images/settings-element-plus.png) | ![Data dictionary list](docs/images/dictionaries-element-plus.png) |

| Edit a setting | Manage dictionary items |
| --- | --- |
| ![Runtime settings editor](docs/images/settings-edit-element-plus.png) | ![Data dictionary item editor](docs/images/dictionary-items-element-plus.png) |

<details>
<summary>View users, roles, menus, and operation logs</summary>

| Users | Roles |
| --- | --- |
| ![Element Plus user management](docs/images/users-element-plus.png) | ![Element Plus role management](docs/images/roles-element-plus.png) |

| Menus and button permissions | Operation logs |
| --- | --- |
| ![Element Plus menu management](docs/images/menus-element-plus.png) | ![Element Plus operation logs](docs/images/operation-logs-element-plus.png) |

</details>

## Core Features

- **Authentication and security:** JWT sessions, token blacklist, bcrypt password hashing, and login throttling.
- **RBAC:** Casbin route authorization with directory, menu, and button permissions plus path-parameter matching.
- **Privilege guards:** every request is authorized against the user's enabled roles in the database, so changes apply immediately. Only a super admin can grant the super-admin role or bind APIs to menus; other admins can only grant menus they hold and cannot change their own roles or status.
- **Automatic policy sync:** assigning menus to a role maintains the matching Casbin policies from linked APIs.
- **System management** covers users, roles, menus, APIs, and data dictionaries. Each dictionary groups options with a stored value, display label, sort order, and enabled status.
- **Operation auditing:** operator, module, request, response, result, source IP, and latency with search and cleanup.
- **Runtime settings** support group, keyword, and status filters, plus individual and bulk edits. Each setting keeps its original key and value type. Admin publishes enabled settings to Redis for services to read by key.
- **Task system:** Asynq queues support immediate, delayed, and unique tasks. A dedicated scheduler enqueues cron tasks.
- **File uploads** support local storage, date folders, randomized filenames, size limits, and MIME validation. The upload demo is disabled by default and can be enabled explicitly. [Build Your Business Module](#build-your-business-module)
- **Delivery and deployment:** embedded frontend, MySQL / PostgreSQL support, and Docker Compose.

## Tech Stack

| Backend | Frontend | Infrastructure |
| --- | --- | --- |
| Go · Gin · GORM · Casbin · JWT | Vue 3 · Element Plus · Vite · Pinia | MySQL / PostgreSQL · Redis · Asynq · Docker |

## Run in 3 Minutes

### Docker Compose

The default deployment uses bundled PostgreSQL and Redis. API and Admin each run in one container. Worker and Scheduler support multiple replicas on the same server and default to one container each. On first installation or upgrade, the applications start after the one-off `migrate` job succeeds.

Install Git and Docker, then run the following commands for a first installation. For an existing checkout, run `git fetch origin` and `git switch 2.0.0` to switch to this version, then follow the upgrade steps below.

```bash
git clone --branch 2.0.0 https://github.com/kar1hsu/backplane.git
cd backplane/deploy

cp .env.example .env
cp ../config/config.yaml.example config.yaml
# Set POSTGRES_PASSWORD and REDIS_PASSWORD in .env. Generate JWT_SECRET with openssl rand -hex 32.
docker compose up -d --build api admin worker scheduler
```

Admin serves the Vue panel and `/admin/*` at `127.0.0.1:8081` by default. The API uses port `8080`. Set `API_PORT` and `ADMIN_PORT` in `.env` to change the published ports. `ADMIN_BIND_ADDRESS` controls the host address for Admin. MySQL, PostgreSQL, and Redis publish their ports on loopback. [Admin login](http://127.0.0.1:8081/#/login) · [API health check](http://127.0.0.1:8080/api/health)

The unauthenticated `/api/ready` and `/admin/ready` endpoints check each application's database and Redis pools within 2 seconds. Healthy dependencies return HTTP 200, and failures return HTTP 503. `data.checks` reports `database` and `redis` as `up` or `down`. `/api/health` checks whether the API process responds. Compose allows a 10-second startup grace period. During normal operation it runs readiness probes every 10 seconds, marks a container `unhealthy` after 3 consecutive failures, and restores `healthy` after its next successful check. Inspect these states with `docker compose ps`. Health status alone does not trigger an automatic restart.

To use bundled MySQL, set `COMPOSE_FILE=docker-compose.yaml:docker-compose.mysql.yaml` and `MYSQL_ROOT_PASSWORD` in `deploy/.env`, then use the same startup command. This combination requires Docker Compose 2.24.4 or later. Migration waits for the selected database to become healthy. [Compose override rules](https://docs.docker.com/reference/compose-file/merge/#replace-value)

API and Admin share a database and Redis instance. Once the current version's migration has completed and its dependencies are running, use the corresponding command from `deploy` to update either service.

```bash
docker compose up -d --build --no-deps api
docker compose up -d --build --no-deps admin
```

To build an image separately, run `docker compose build api` or `docker compose build admin` from `deploy`.

The `migrate` job runs versioned SQL for MySQL or PostgreSQL and seeds permissions and the `admin` account. Its initial password comes from `ADMIN_PASSWORD`. If the value is empty, retrieve the generated password with `docker compose logs migrate` after the first migration. Change it after signing in.

Upgrades from `9a900db` preserve the published schema files and their checksums. A new schema migration adds `dictionary_id` and its foreign key, and a separate data migration converts unambiguous legacy `select` options into dictionaries. Stored values, option labels, enabled states and the original `options` column are retained through the compatibility window. Access to the dictionary choices endpoint inherits the existing configuration menu binding and effective list permission. Custom menus and policies are preserved.

Back up the database before upgrading and keep the existing Compose project name and volumes. For an existing bundled MySQL deployment, set the MySQL `COMPOSE_FILE` before upgrading to keep using that database. If an existing PostgreSQL deployment references `docker-compose.postgres.yaml`, remove that `COMPOSE_FILE` setting from `.env` to use the base file, which now includes PostgreSQL. From `deploy`, build the images, stop application writes, run the migrator, and start the new applications after it succeeds. Compose also checks the migration exit status.

For the first upgrade to the new Scheduler, avoid the `02:00` run in the configured time zone. Stop the old Scheduler before starting the new one. The new Scheduler considers scheduled times from its process start onward.

```bash
docker compose build
docker compose stop api admin worker scheduler
docker compose run --rm migrate
docker compose up -d
```

Ambiguous options, values outside dictionary constraints and occupied migration dictionary codes keep their original values. Migration logs report each pending configuration ID, key and reason. The panel marks these settings as awaiting a dictionary binding for manual review. Read-only settings must retain their stored value when bound. Values exceeding the dictionary's 64-character limit or containing surrounding whitespace need a separate business decision. Repeated migrations skip completed versions and preserve subsequent manual changes.

On a fresh installation, the System Management group lists Runtime Settings, Data Dictionaries, and Operation Logs in that order. The installer grants dictionary management to the `admin` role. Assign other roles access in Role Management. The former `GET /api/configs/public` endpoint has been removed. [Dictionary and permission migration SQL](apps/migrate/internal/migration/sql/common/data/0002_dictionary_resources.sql)

Settings, dictionaries, and dictionary items start empty. Create them in Admin as needed. To change the panel name, enable a string setting named `site.name` and reload the panel.

A select setting references one dictionary and stores the selected item value. Individual and bulk edits use enabled items from enabled dictionaries. Retired selections remain visible until the setting is reassigned or disabled.

If your old Compose installation still uses the `server` container, keep the same project name and volumes. Before the cutover, run `docker compose stop server` with the old Compose file to free port `8080`. Route `/api/*` to the API and `/admin/*`, admin pages, and frontend assets to Admin in any existing reverse proxy.

### Database, Redis, and CORS Settings

To connect to an existing database or Redis instance, set the applicable connection variables in `deploy/.env`. For PostgreSQL, use `DATABASE_DRIVER=postgres` and set the database port, such as `5432`.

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

If both the database and Redis are already running separately, run these commands from `deploy` on the application server. The applications start after the migration succeeds.

```bash
docker compose run --rm --build --no-deps migrate && \
  docker compose up -d --build --no-deps api admin worker scheduler
```

API and Admin define their CORS policies in their respective `internal/middleware/cors.go` files. Set allowed origins with `api.cors.allow_origins` and `admin.cors.allow_origins`, or override each list in `.env` with `API_CORS_ALLOW_ORIGINS` and `ADMIN_CORS_ALLOW_ORIGINS`. Separate multiple origins with commas. A service without its own setting inherits the legacy `server.allow_origins`. An explicit empty list or no origin settings allows `*`.

### Scaling Worker and Scheduler

Set `WORKER_REPLICAS` and `SCHEDULER_REPLICAS` in `deploy/.env`. Both default to `1`. The following example runs three Worker and two Scheduler containers on one server.

```dotenv
WORKER_REPLICAS=3
SCHEDULER_REPLICAS=2
```

After changing the replica counts in a running deployment, run this command from `deploy`. To scale a single service, specify only that service.

```bash
docker compose up -d --no-deps worker scheduler
```

`task.concurrency` in `config.yaml` controls concurrency per Worker container. By default, `task.queues` assigns descending weights to `critical`, `default`, and `low`.

Scheduler enqueues operation log cleanup on `low` every day at `02:00` in the configured time zone. Replicas that share Redis and the same time zone use the same Asynq TaskID for each job name and scheduled time. Asynq retains the task record for 24 hours after successful processing. Scheduler checks for due jobs every second and retries failed enqueue attempts with the same ID for up to five minutes after the scheduled time. Each attempt has a timeout of up to two seconds. New processes skip occurrences that fell due while all replicas were down or were still waiting for enqueue confirmation when all replicas restarted. Asynq can still retry task execution, so handlers should be safe to rerun.

Compose mounts the shared `app_logs` volume at `/app/logs/`. Worker and Scheduler write and rotate their logs at `worker/<container-hostname>/worker.log` and `scheduler/<container-hostname>/scheduler.log` respectively. Old directories stay in the volume when containers are recreated. For log collection, use `/app/logs/worker/*/worker.log` and `/app/logs/scheduler/*/scheduler.log`. API, Admin, and Migrate write directly under `/app/logs/`.

### Local Development

Install Go 1.25+, Node.js 22+, and Docker Compose, then run from the repository root:

```bash
make dev
# Also start queue consumers and scheduled jobs
make dev DEV_ARGS='--worker --scheduler'
```

This starts isolated PostgreSQL and Redis services, applies SQL migrations, and launches API, Admin, and Vite. Change the default ports in `tmp/dev/.env`, created on the first run.

| Service | Address or port |
| --- | --- |
| Vue development server | [http://127.0.0.1:5173](http://127.0.0.1:5173/#/login) |
| Admin | `http://127.0.0.1:18081` |
| API | `http://127.0.0.1:18080` |
| PostgreSQL / Redis | `127.0.0.1:25432` / `127.0.0.1:26379` |

Log in as `admin` with the initial `BACKPLANE_DEV_ADMIN_PASSWORD` from `tmp/dev/.env`. Configuration, logs, and uploaded files also live under the ignored `tmp/dev/` directory. Restarts preserve configuration and data. Vue supports hot updates; restart the command after changing Go code. Press `Ctrl-C` to stop the application processes started by this command. `make dev-down` stops the development database and Redis while preserving their volumes. The `backplane-dev` Compose project uses separate data from the deployment in `deploy`.

To connect to an existing database manually, prepare MySQL 8+ or PostgreSQL 14+, and Redis 6+, then follow the individual steps:

```bash
git clone --branch 2.0.0 https://github.com/kar1hsu/backplane.git
cd backplane

cp config/config.yaml.example config/config.yaml
# Configure the database and Redis. Run the migration on first install and upgrades.
go run ./apps/migrate
go run ./apps/api
```

To start Admin, set `jwt.secret` in `config/config.yaml` to the output of `openssl rand -hex 32`. In a second terminal, run the following commands from the repository root.

```bash
npm ci --prefix web/admin
npm run build --prefix web/admin
go run ./apps/admin
```

The Vue build writes to `web/admin/dist`, which Admin embeds at compile time. Go code that previously used `backplane.AdminDist` can import `github.com/kar1hsu/backplane/web/admin` and use `admin.Dist()` to read `index.html` at the filesystem root.

The API reads `server.port` and Admin reads `server.admin_port`. For the first local login, use `seed.admin_password` or the random password printed by the migration command. Running `npm run dev` in `web/admin` proxies `/api` to port `8080` and `/admin` to port `8081`. [Admin login](http://127.0.0.1:8081/#/login) · [Frontend development server](http://localhost:5173/#/login)

Start the Worker or Scheduler from the repository root as needed. To run both, use a separate terminal for each command.

```bash
go run ./apps/worker
go run ./apps/scheduler
```

On local runs, each application writes and rotates its own `<service>.log` file. For example, `go run ./apps/worker` writes to `logs/worker.log` by default. Use `log.directory` or `LOG_DIRECTORY` to change the local log directory.

## Build Your Business Module

API and Admin each enter their own `internal/app.Run` from `main.go`. Each reads its configuration, opens its logger, database pool and Redis client, and passes those dependencies to its routes and handlers. API serves health checks and an optional upload demo. Admin wires JWT, Casbin, auditing, runtime settings, and data dictionaries. Each application drains its HTTP requests before closing its resources.

Services read settings through `internal/setting`. For example, the upload handler uses `site.resource_domain` to build resource URLs. Admin exposes `/admin/configs` and `/admin/dictionaries` for management. The panel sends the record revision with edits and reports concurrent changes. A dictionary and its items are saved in one transaction. Item values are unique and case-sensitive within each dictionary.

`POST /api/upload` is disabled by default and returns 404. For local testing, set `api.upload.enabled: true` in YAML or start the API with `API_UPLOAD_ENABLED=true`. Compose reads this variable from `deploy/.env`. An empty value falls back to YAML. The enabled demo accepts unauthenticated uploads. Add authentication and rate limiting when integrating it into your application.

A module only needs to implement `server.Module`:

```go
type Module interface {
	Name() string
	RegisterRoutes(rg *gin.RouterGroup)
}
```

Routes added in `RegisterRoutes` in `apps/api/internal/router` belong to the `/api` group. Register modules with their own route prefixes in `apps/api/main.go`.

```go
if err := app.Run(ctx, *cfgFile, yourmodule.New()); err != nil {
	log.Fatal(err)
}
```

If a module needs the database or Redis, pass the service's connections to its constructor in `apps/api/internal/app` and register the module with `router.New`.

Recommended workflow:

1. Register routes in `apps/api` or `apps/admin`. Add handlers and business logic under that service's `internal/handler` and `internal/service`.
2. Place service-specific queries in its `internal/repository`. Keep shared table models and queries in the repository-level `internal/model` and `internal/repository`.
3. Add a versioned SQL file under `apps/migrate/internal/migration/sql`. Put schema changes in `<dialect>/schema` and data upgrades in `<dialect>/data` or `common/data`. Number each stage consecutively from `0001`, with common and dialect-specific files sharing that sequence. Separate statements with a line containing `-- +statement`. The `backplane_schema_migrations` table records applied filenames and checksums. Use a new version for subsequent changes.

4. Add the admin page, route, menu, and permission identifiers.
5. Link APIs to menus so role assignment can synchronize Casbin policies automatically.

Legacy option conversion preserves JSON numbers at their original precision through the separately versioned `0004_config_dictionaries.go` data migration. It shares the data SQL version sequence and transaction handling. Its complete source is embedded and checksummed, so later corrections also require a new version.

### Typed Requests and Task Operations

The response format remains `{ code, message, data }`. [api-client.ts](web/admin/src/utils/api-client.ts) provides `ApiResponse<T>`, pagination types, and a common `ApiError` that distinguishes revision conflicts, validation, forbidden access, expired sessions, network failures, and server errors. User, role, menu, audit log, settings, and dictionary requests now have typed contracts. Pages can retain edits and show actionable errors. Run `npm test --prefix web/admin` with Node.js 22+ to check response and error handling.

The “任务运维” page requires `ops:task:read` and shows configured Cron schedules and time zones, queue backlog, tasks awaiting retry, and archived failures. It only offers queries and manual refresh, without retry, delete, or pause controls or task payloads. The next scheduled time is calculated from configuration and does not indicate that a Scheduler process is running. It reads the same Redis as Worker and returns `503` if Redis is unavailable.

## Project Layout

Multiple services can import the repository-level `internal/` packages. Go limits imports of each service’s own `internal/` packages to that service’s directory tree. For example, only code under `apps/api` can import a package from `apps/api/internal`. [Go module layout](https://go.dev/doc/modules/layout)

```text
backplane/
├── Makefile                # development start and stop commands
├── scripts/dev             # local app processes and development dependencies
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
│   └── task/               # task client, task types, and schedule definitions
├── web/                    # frontend projects by application
│   └── admin/              # Vue 3 admin panel and embedded dist
└── apps/
    ├── admin/
    │   ├── main.go
    │   ├── config/         # Casbin model
    │   └── internal/       # admin routes, auth middleware, responses, business logic and repositories
    ├── api/
    │   ├── main.go
    │   └── internal/       # health checks, upload middleware, responses and storage
    ├── migrate/            # versioned SQL migrations and initial bootstrap
    ├── scheduler/
    │   ├── main.go
    │   └── internal/       # app starts the scheduler, schedule dispatches and retries, handler registers jobs
    └── worker/
        ├── main.go
        └── internal/       # app starts the consumer, handler processes email and audit log cleanup
```

## Quality Checks

GitHub Actions runs CI on pushes to `2.0.0` and `master`, and on pull requests targeting either branch. The workflow builds and tests each application independently, checks Compose, and verifies fresh installs and upgrades from `9a900db` with legacy data on both MySQL and PostgreSQL. Each scenario runs the current migrator twice. Admin HTTP acceptance tests share production assembly and check ordinary-role access, denied requests, persisted audit records, and agreement between Gin routes and `sys_api`. Scheduler integration tests use real Redis to verify concurrent submissions, late retries after completion, and the next day's occurrence. Only Admin requires the frontend built from `web/admin`. Run the frontend and Go checks from the repository root.

```bash
npm ci --prefix web/admin
npm run build --prefix web/admin
go test ./web/admin
npm test --prefix web/admin
go test ./...
go vet ./...
golangci-lint run
```

## License

This project uses the [MIT license](LICENSE), with the license text from the [Open Source Initiative](https://opensource.org/license/mit).

## Acknowledgements

Thanks to [Gin](https://gin-gonic.com/), [GORM](https://gorm.io/), [Casbin](https://casbin.org/), [Vue](https://vuejs.org/), [Element Plus](https://element-plus.org/), and the wider open-source community.

If Backplane helps you, please consider giving the [GitHub repository](https://github.com/kar1hsu/backplane) a Star. Issues and pull requests are welcome.

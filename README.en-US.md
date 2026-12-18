# Backplane

[![main CI](https://github.com/kar1hsu/backplane/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/kar1hsu/backplane/actions/workflows/ci.yml?query=branch%3Amain)

English | [简体中文](README.md)

**A modular Go foundation for building applications faster.**

Backplane is a full-stack framework for Go and Vue 3. Build your Gin API, Vue admin panel, and background jobs in one repository. The admin panel comes with sign-in, role-based permissions, runtime settings, and audit logs so you can start with your first business feature.

Use [`make dev`](#local-development) for local development and [Docker Compose](#docker-compose) to deploy on a single server. API and Admin share one Go module and can be built and deployed independently. The Admin binary includes the compiled Vue app.

[Applications](#applications) · [Screenshots](#screenshots) · [Build a module](#build-your-business-module) · [Project layout](#project-layout) · [Development and operations](#development-and-operations-commands)

## Applications

| Application | What it does | Where to start |
| --- | --- | --- |
| API | Serves your client-facing endpoints. Includes health checks and an optional file upload example. | [Gin routes](apps/api/internal/router/router.go) |
| Admin | Manages users, roles, menus, settings, and data dictionaries. Shows audit logs and task activity. | [Admin routes](apps/admin/internal/router/router.go) · [Vue app](web/admin/src) |
| Scheduler | Evaluates cron schedules in the configured time zone and enqueues due tasks in Redis. | [Schedules](internal/task/schedules.go) · [Job registration](apps/scheduler/internal/handler) |
| Worker | Consumes queued tasks, runs your handlers, and records each attempt. | [Task handlers](apps/worker/internal/handler) |
| Migrate | Runs SQL migrations once at startup. On first install, it initializes permissions, built-in settings, and the admin account. | [Schema and seed SQL](apps/migrate/internal/migration/sql) |

Operation log cleanup shows how the apps work together. Every day at `02:00` in the system time zone, Scheduler enqueues the job. A Worker reads the retention period (`log.operation_retain_days`) configured in Admin and deletes expired records. The default value of `0` skips deletion. [Task Operations](#dashboard-and-task-operations) shows how many records were deleted or why the run was skipped.

## Screenshots

The screenshots show a fresh installation with sample users, roles, settings, and dictionaries added for demonstration.

| Login | Dashboard |
| --- | --- |
| ![Element Plus login](docs/images/login-element-plus.png) | ![Element Plus dashboard](docs/images/admin-element-plus.png) |

| Queue without a consumer | Recent cleanup attempts |
| --- | --- |
| ![A pending task with no worker listening](docs/images/task-alert-element-plus.png) | ![Deleted row counts and skipped cleanups](docs/images/task-executions-element-plus.png) |

<details>
<summary>More screenshots of settings, data dictionaries, permissions, and audit logs</summary>

| Runtime settings | Data dictionaries |
| --- | --- |
| ![Runtime settings list](docs/images/settings-element-plus.png) | ![Data dictionary list](docs/images/dictionaries-element-plus.png) |

| Edit a setting | Manage dictionary items |
| --- | --- |
| ![Runtime settings editor](docs/images/settings-edit-element-plus.png) | ![Data dictionary item editor](docs/images/dictionary-items-element-plus.png) |

| Edit multiple settings | Impact of dictionary changes |
| --- | --- |
| ![Bulk editing runtime settings](docs/images/settings-batch-element-plus.png) | ![Review affected settings before saving](docs/images/dictionary-impact-element-plus.png) |

| Users | Roles |
| --- | --- |
| ![Element Plus user management](docs/images/users-element-plus.png) | ![Element Plus role management](docs/images/roles-element-plus.png) |

| User permission preview | Changes before saving a menu assignment |
| --- | --- |
| ![User permission preview](docs/images/permission-preview-element-plus.png) | ![Changes before saving a menu assignment](docs/images/role-changes-element-plus.png) |

| Menu management | Operation logs |
| --- | --- |
| ![Element Plus menu management](docs/images/menus-element-plus.png) | ![Element Plus operation logs](docs/images/operation-logs-element-plus.png) |

| Login logs | Setting history |
| --- | --- |
| ![Login and logout records](docs/images/login-logs-element-plus.png) | ![Before and after values in operation details](docs/images/audit-changes-element-plus.png) |

</details>

## Core Features

- **Business APIs** use Gin routes. Each module can register its own URL prefix. The optional [file upload example](#file-uploads-and-access) checks size and MIME type and stores files locally in dated folders with random names. Uploads are off by default. File serving can be enabled separately.
- **Admin authentication and authorization** include JWT sessions, token revocation, bcrypt password hashing, and login throttling. Casbin checks HTTP methods and paths, including route parameters. Assigning menus and buttons to a role synchronizes the associated API permissions.
- **Access management** includes user filters, role copying, permission previews, and a summary of changes before you save an assignment. Each request checks the user's enabled roles. Only super admins can grant the super-admin role or bind APIs to menus. Other admins can assign only menus they hold and cannot change their own roles or status.
- **Runtime settings and data dictionaries** support filtering by group, keyword, and status, plus individual and bulk edits. Keys and types are fixed at creation. Select fields use dictionary entries with labels, stored values, sort order, and an enabled flag. Review affected settings before saving a dictionary.
- **Audit logs** separate sign-in and sign-out events from admin operations. Each log has its own viewing and CSV export permissions. Filter by account, IP, time, result, or keyword and compare changes to settings, dictionaries, and permissions.
- **Background jobs and scheduling** use Asynq and Redis. Worker and Scheduler support multiple replicas. Scheduler deduplicates jobs by scheduled occurrence. The dashboard shows system health and queue backlogs according to the user's permissions. Task Operations shows live instances, backlog alerts, recent attempts, and failure reasons.

## Tech Stack

| Backend | Frontend | Infrastructure |
| --- | --- | --- |
| Go · Gin · GORM · Casbin · JWT | Vue 3 · Element Plus · Vite · Pinia | PostgreSQL / MySQL · Redis · Asynq · Docker Compose |

## Quick Start

This guide covers Backplane 2.0.0. The default branch is `main` and development takes place on `2.0.0`. The [1.0.0 archive](https://github.com/kar1hsu/backplane/tree/1.0.0) preserves the previous code and deployment guide. **Version 2.0.0 is under development. Start with an empty database.** The [local development setup](#local-development) provisions isolated PostgreSQL and Redis services for you.

### Docker Compose

The default deployment uses bundled PostgreSQL and Redis. API and Admin each run in one container. Worker and Scheduler support multiple replicas on the same server and default to one container each. On first installation or upgrade, the applications start after the one-off `migrate` job succeeds.

Long-running containers restart after their process exits or Docker restarts, unless they were stopped manually. The bundled Redis uses AOF and syncs writes to disk every second. If an existing Redis instance uses only RDB snapshots, follow the online conversion procedure before recreating the container with the new configuration. [Redis persistence documentation](https://redis.io/docs/latest/management/persistence/)

Install Git and Docker, then run the following commands for a first installation. For an existing checkout, run `git fetch origin` and `git switch main` to use the main branch. When switching from an older version, initialize an empty database as described below.

```bash
git clone --branch main https://github.com/kar1hsu/backplane.git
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

The `migrate` job runs versioned SQL for MySQL or PostgreSQL and seeds permissions and the `admin` account. Its initial password comes from `ADMIN_PASSWORD`. If the value is empty, retrieve the generated password with `docker compose logs migrate` after the first migration. After your first sign-in, open your profile at the top right, change your password, and sign in again.

This version is under development. SQL initializes the current structure directly; it does not upgrade earlier development databases. Each dialect has one `0001_init.sql`, and the complete API catalog, menus, buttons, and role bindings live in the [RBAC bootstrap SQL](apps/migrate/internal/migration/sql/common/bootstrap/rbac.sql). The migration ledger records filenames and checksums. Repeated runs preserve existing accounts and application data. Users, roles and menus now have edit revisions. Users also record the last login time and IP. Audit records include a category and field changes. Development databases initialized with an earlier `0001_init.sql` will fail checksum validation. Back up any data you need and start with a new empty database.

The System Management group lists Runtime Settings, Data Dictionaries, Operation Logs, and Login Logs in that order. The `admin` role receives the built-in permissions. Grant access to other roles through Role Management.

On first install, the [settings SQL](apps/migrate/internal/migration/sql/common/bootstrap/settings.sql) runs in the same transaction as the administrator and permissions. You can edit the six built-in settings directly in Runtime Settings. Each row explains its purpose. Built-in entries cannot be disabled or deleted. You can still add custom settings. Dictionaries and items start empty. Running `migrate` on an initialized database leaves existing and missing settings untouched.

| Group | Key | Initial value |
| --- | --- | --- |
| Site | `site.name` | Backplane Admin. Reload the panel after changing it |
| Site | `site.resource_domain` | Empty. Uploads use the file access rules below |
| Login | `security.login_fail_limit` | 5 attempts |
| Login | `security.login_lock_minutes` | 15 minutes |
| Login | `security.password_min_length` | 6 characters |
| Logs | `log.operation_retain_days` | 0 days, automatic cleanup off |

The list compares the database with Redis. A pending status after a save means the database write succeeded. Retry the sync for that key or refresh all cached values. An unknown status means the cache could not be read. Open Change History to see retained operations for the selected key.

A select setting references one dictionary and stores the selected item value. Individual and bulk edits use enabled items from enabled dictionaries. Before disabling a dictionary or disabling, removing, or changing an item value, the editor checks references again and lists affected settings. Users without permission to list settings see reference counts only. Confirmation preserves the stored values. Retired selections remain visible until the setting is reassigned or disabled. A referenced dictionary cannot be deleted.

When affected references change during confirmation, the editor shows the latest list for review. Custom clients can send the `references.version` from the dictionary details as `reference_version` on update. Send an empty string if there are no references. The server checks this version within the transaction and returns business code `409` on a mismatch, leaving the dictionary and its items unchanged.

Route `/api/*` and any enabled local file prefix (default `/uploads/*`) to API. Route `/admin/*`, admin pages, and frontend assets to Admin.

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
REDIS_DB=0
REDIS_KEY_PREFIX=backplane:
```

When using external dependencies, prepare the dependencies for your setup from the `deploy` directory.

- For an external database and bundled Redis, run `docker compose up -d --wait redis`.
- For external Redis and bundled PostgreSQL, run `docker compose up -d --wait pgsql`. For bundled MySQL, configure the MySQL override described above and run `docker compose up -d --wait mysql`.
- When both are external, make sure both services are ready.

Run the migration after the dependencies are ready. The applications start after it succeeds.

```bash
docker compose run --rm --build --no-deps migrate && \
  docker compose up -d --build --no-deps api admin worker scheduler
```

Admin uses an embedded Casbin model by default. If an existing configuration uses the previous default path `config/rbac_model.conf`, clear `casbin.model_path` to use the embedded model. For a custom model, specify a file Admin can read. In a container deployment, mount the model at that path.

API and Admin define their CORS policies in their respective `internal/middleware/cors.go` files. Set allowed origins with `api.cors.allow_origins` and `admin.cors.allow_origins`, or override each list in `.env` with `API_CORS_ALLOW_ORIGINS` and `ADMIN_CORS_ALLOW_ORIGINS`. Separate multiple origins with commas. Each service reads only its own setting. An absent or explicitly empty list allows `*` for that service.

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

Use the same Redis database and `redis.key_prefix` for every service in one project. Give projects sharing a database distinct prefixes such as `shop:` and `billing:`. Keep short names in `task.queues`. Scheduler and Worker map `low` to `shop:low` or `billing:low` automatically. Asynq deduplicates task IDs within each queue. Task Operations shows only matching queues and Workers and displays short names. Redis resources and global Asynq indexes remain shared.

Queue prefixes get a trailing `:` if needed, so `shop` and `shop:` map to the same queues. An empty prefix keeps names such as `low` unchanged. Custom producers should specify the physical queue with `asynq.Queue(task.NewQueueNames(cfg.Redis.KeyPrefix).Physical("low"))`. Specify `default` explicitly as well.

**When changing queue prefixes**, stop the old Scheduler and other producers first. Let old Workers drain pending, active, scheduled and retry tasks before switching Admin, Worker and Scheduler together. This applies to the first upgrade from unprefixed queues. Existing tasks do not move automatically.

Scheduler enqueues operation log cleanup on `low` every day at `02:00` in the configured time zone. Replicas that share a Redis database, queue prefix and time zone use the same Asynq TaskID for each job name and scheduled time. Asynq retains the task record for 24 hours after successful processing. Scheduler checks for due jobs every second and retries failed enqueue attempts with the same ID for up to five minutes after the scheduled time. Each attempt has a timeout of up to two seconds. New processes skip occurrences that fell due while all replicas were down or were still waiting for enqueue confirmation when all replicas restarted. Asynq can still retry task execution, so handlers should be safe to rerun.

Compose mounts the shared `app_logs` volume at `/app/logs/`. Worker and Scheduler write and rotate their logs at `worker/<container-hostname>/worker.log` and `scheduler/<container-hostname>/scheduler.log` respectively. Old directories stay in the volume when containers are recreated. For log collection, use `/app/logs/worker/*/worker.log` and `/app/logs/scheduler/*/scheduler.log`. API, Admin, and Migrate write directly under `/app/logs/`.

### Local Development

Install Go 1.25+, Node.js 22.6+, and Docker Compose. Run these commands from the repository root.

```bash
make dev
```

To include Worker and Scheduler, use this command instead.

```bash
make dev DEV_ARGS='--worker --scheduler'
```

Both commands start isolated PostgreSQL and Redis services, apply SQL migrations, and launch API, Admin, and Vite. Change the default ports in `tmp/dev/.env`, created on the first run.

| Service | Address or port |
| --- | --- |
| Vue development server | [http://127.0.0.1:5173](http://127.0.0.1:5173/#/login) |
| Admin | `http://127.0.0.1:18081` |
| API | `http://127.0.0.1:18080` |
| PostgreSQL / Redis | `127.0.0.1:25432` / `127.0.0.1:26379` |

Log in as `admin` with the initial `BACKPLANE_DEV_ADMIN_PASSWORD` from `tmp/dev/.env`. Configuration, logs, and uploaded files also live under the ignored `tmp/dev/` directory. Restarts preserve configuration and data. Vue supports hot updates; restart the command after changing Go code. Press `Ctrl-C` to stop the application processes started by this command. `make dev-down` stops the development database and Redis while preserving their volumes. The `backplane-dev` Compose project uses separate data from the deployment in `deploy`.

To connect to an existing database manually, prepare MySQL 8+ or PostgreSQL 14+, and Redis 6+, then follow the individual steps:

```bash
git clone --branch main https://github.com/kar1hsu/backplane.git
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

The Vue build writes to `web/admin/dist`, which Admin embeds at compile time. Import `github.com/kar1hsu/backplane/web/admin` and use `admin.Dist()` to read `index.html` at the filesystem root.

The API reads `server.port` and Admin reads `server.admin_port`. For the first local login, use `seed.admin_password` or the random password printed by the migration command. Running `npm run dev` in `web/admin` proxies `/api` and `/uploads` to port `8080` and `/admin` to port `8081`. [Admin login](http://127.0.0.1:8081/#/login) · [Frontend development server](http://localhost:5173/#/login)

Start the Worker or Scheduler from the repository root as needed. To run both, use a separate terminal for each command.

```bash
go run ./apps/worker
go run ./apps/scheduler
```

On local runs, each application writes and rotates its own `<service>.log` file. For example, `go run ./apps/worker` writes to `logs/worker.log` by default. Use `log.directory` or `LOG_DIRECTORY` to change the local log directory.

### Development and Operations Commands

Run these commands from the repository root. For an environment started with `make dev`, add `MODE=dev` to the diagnostics, migration status, log, or backup command. For example, `make doctor MODE=dev` reuses the configuration in `tmp/dev/` without starting or recreating dependencies.

| Command | Default target | Purpose |
| --- | --- | --- |
| `make doctor` | Local config | Check Go, Node, npm, configuration, database, Redis, and service ports. Dev mode also checks Compose and Vite |
| `make migrate-status` | Local config | Read SQL versions, filenames, and checksums without creating tables or an administrator, even on an empty database |
| `make check` | Working tree | Install frontend dependencies as needed, test, type-check, and build the frontend, then run Go race tests, `go vet`, and `golangci-lint` when installed |
| `make logs SERVICE=worker` | Compose | Show the latest 100 lines. Omit `SERVICE` for all services or add `TAIL=50 FOLLOW=1` to follow the output |
| `make backup` | Compose | Dump the configured PostgreSQL or MySQL database to `backups/*.sql.gz`. Override the directory with `BACKUP_DIR` |

- **Local mode** reads `config/config.yaml` and application environment variables. Pass `CONFIG=path` to doctor or migration status for a different file. Run `make logs MODE=local SERVICE=api` to read files in `logs/`, or set `LOG_DIRECTORY` for a custom location.
- **Compose mode** uses `deploy/.env`. Run `make doctor MODE=compose` to check published ports and both containers' readiness probes. Run `make migrate-status MODE=compose` to compare the database with the SQL embedded in the current migration image. To check new source code, first run `docker compose build migrate` in `deploy/`.
- **Migration status** prints the database driver, version, filename, and result for each migration. The possible results are `applied` (matches), `pending` (awaiting migration), `mismatch` (gap or changed file), and `newer` (a version absent from this binary). The command exits with 0 only when every version matches. It does not verify bootstrap data such as roles and menus.

Backups require Bash, gzip, and a running database. Compose runs a temporary client, using PostgreSQL by default. MySQL uses the `docker-compose.mysql.yaml` override described above. For external MySQL, you can also run `COMPOSE_FILE=docker-compose.yaml:docker-compose.mysql.yaml make backup` for a single invocation. The compressed SQL file is readable and writable only by its owner. Back up uploads and Redis separately. Test restores in an empty database by feeding the decompressed SQL to `psql` for PostgreSQL or `mysql` for MySQL.

### File Uploads and Access

Anonymous uploads and local file reads are off by default. To try the demo locally, run the second command in a separate terminal.

```bash
API_UPLOAD_ENABLED=true make dev
curl -F file=@docs/images/login-element-plus.png -F folder=examples http://127.0.0.1:18080/api/upload
```

Open `data.full_url` after a successful upload. Omitting `folder` selects a date directory in the application's time zone.

| Response field | Meaning |
| --- | --- |
| `path` | Relative storage path, suitable for saving in application records |
| `url` | `storage.public_url` joined with `path`, starting with `/uploads/` by default |
| `resource_domain` | Valid HTTP(S) origin from `site.resource_domain`, empty by default |
| `full_url` | An absolute `url` takes precedence. Relative URLs use the configured resource domain or fall back to the upload request's scheme and host |

`api.upload.enabled` controls `POST /api/upload`. The demo accepts anonymous requests. Add authentication and rate limiting before using it in a real application. By default, `storage.serve_local` follows the upload switch. To serve existing files only, set `API_UPLOAD_ENABLED=false` and `STORAGE_SERVE_LOCAL=true`. API serves regular files matching the storage naming rules and allowed types via GET and HEAD, supports range requests, and never lists directories.

Compose mounts `UPLOAD_DIR` from `deploy/.env` at `/app/storage/uploads`. Set `STORAGE_PUBLIC_URL` to change the public prefix and pass the same variable to Vite during development. If a reverse proxy terminates HTTPS, set `site.resource_domain` to the public origin, such as `https://cdn.example.com`. An absolute HTTP(S) `storage.public_url` delegates access to an external server and disables the local route. Files still go to disk. To use object storage, implement `apps/api/internal/storage.Store` and inject it during API startup.

## Build Your Business Module

### Add your first API endpoint

Start with a public product list. In `RegisterRoutes` in the [API router](apps/api/internal/router/router.go), add the following code just after `rg.GET("/ready", healthHandler.Ready)`. Placing it before the upload check keeps the endpoint available when uploads are disabled.

```go
rg.GET("/products", func(c *gin.Context) {
	response.OK(c, []gin.H{{"id": 1, "name": "Notebook"}})
})
```

Run `make dev` from the repository root. If it is already running, stop it with `Ctrl-C` and start it again. From a second terminal, call the API on its default development port.

```bash
curl http://127.0.0.1:18080/api/products
```

```json
{"code":0,"message":"success","data":[{"id":1,"name":"Notebook"}]}
```

This example returns static data. Add authentication middleware in API for endpoints that require a signed-in user. Admin's JWT and Casbin policies apply only to the admin service.

### Connect the database and the admin panel

1. **Define the schema and queries.** Add tables to `apps/migrate/internal/migration/sql/<dialect>/schema/0001_init.sql`. Put `-- +statement` on its own line between statements. During development, edit the initialization SQL directly and verify changes on a fresh database. The migration ledger checks previously applied files by checksum. Put shared models and queries in [`internal/model`](internal/model) and [`internal/repository`](internal/repository).
2. **Implement the endpoints.** Replace the static list with a handler, service, and repository under `apps/api/internal`. Register administrative actions such as publishing a product in [Admin's protected route group](apps/admin/internal/router/router.go) to reuse authorization and auditing.
3. **Add the admin pages.** Build the list and editor in [`web/admin/src`](web/admin/src), then register the [Vue routes](web/admin/src/router/index.ts). Add the admin endpoints, menus, buttons, and bindings to the [RBAC bootstrap SQL](apps/migrate/internal/migration/sql/common/bootstrap/rbac.sql).
4. **Check permissions.** Give a regular role access to the product list. Verify that the user can view products and cannot publish them. Grant the publish button permission and verify that the same request now succeeds. Admin synchronizes the corresponding Casbin policies when you assign menus.

### Register modules and pass dependencies

API and Admin each call their own `internal/app.Run` from `main.go`. Each reads its configuration, sets up logging, opens a database pool and a Redis client, and passes these dependencies to its routes and handlers. Both drain HTTP requests before closing their connections.

The built-in API module uses the `/api` prefix. For a separate prefix, implement [`server.Module`](internal/server/server.go) and call `app.Run(ctx, *cfgFile, yourmodule.New())` in [`apps/api/main.go`](apps/api/main.go). Returning `"catalog"` from `Name()` mounts the module at `/catalog`.

```go
type Module interface {
	Name() string
	RegisterRoutes(rg *gin.RouterGroup)
}
```

If your module needs a database or Redis, pass the existing connections to its constructor during [API startup](apps/api/internal/app/app.go), then register the module with `router.New`.

Services read settings by key through [`internal/setting`](internal/setting). For example, the upload handler reads `site.resource_domain` to build resource URLs. Admin manages settings and dictionaries through `/admin/configs` and `/admin/dictionaries` and publishes enabled settings to Redis. The panel submits record revisions and prompts users to reload after concurrent edits. A dictionary and its items are saved in one transaction. Item values are unique and case-sensitive within a dictionary.

### Users and Role Permissions

- Filter users by username, phone number, role, or status. The list shows the most recent successful login time and IP. Editing sends only changed fields. Administrators can reset passwords separately. Changing your own password from the profile requires your current password.
- Search registered pages in the menu editor or type a custom route. Move children before converting their parent to a button. Super administrators can link and unlink APIs.
- To copy a role, enter a new name and code. Role creation, menu and button assignments, and policy generation run in one transaction. Direct API grants and super administrator status are excluded. Review added and removed items before saving menu assignments.
- Preview the navigation and buttons granted by enabled roles. The API tab respects the operator's permission to read rules. Casbin does not track how each grant was created. A menu match means the method and path coincide with a menu binding.

Custom clients need to send the following fields. Responses retain the `{ code, message, data }` format.

| Endpoint | Request contract |
| --- | --- |
| `PUT /admin/users/:id` | Send the user’s `revision` and changed fields. A password reset sends only `revision` and `password`. |
| `GET /admin/profile` and `GET /admin/tasks` | Return the system `timezone` for last login and task timestamps. |
| `PUT /admin/profile` and `PUT /admin/profile/password` | Use the `revision` from `GET /admin/profile`. Profile updates accept `nickname` and `avatar`. Password changes take `old_password` and `new_password`. |
| `GET /admin/configs?view=overview` | Returns settings, cache status, and the orphan key count. Each row has a `builtin` flag. Omitting `view` still returns an array. |
| `GET /admin/dictionaries/:id` | Includes `references` when in use. Setting details require permission to list settings. |
| `PUT /admin/configs` | Each entry in `items` requires `id`, `key`, `revision`, and `value`. Missing or null `value` fields and revision conflicts reject the whole batch. Send `""` explicitly to clear a field that allows it. |
| `POST /admin/roles` | Optional `menu_ids`. Assigning a nonempty list requires permission to assign menus. |
| `GET /admin/roles/:id` | Returns the role, its menus and the assignment version `menu_version`. Add `?preview=1` to include effective `api_rules` when applicable and permitted. |
| `PUT /admin/roles/:id` and `PUT /admin/menus/:id` | Send the `revision` read when opening the editor, even for menu API bindings alone. Stale edits return business code `409`. Role menu assignments use a separate `menu_version`. |
| `PUT /admin/roles/:id/menus` | Send `menu_ids` and the `menu_version` read when opening the dialog. An empty array clears the assignment. If someone has changed the assignment, the server returns business code `409` and keeps the latest assignment. |

On business code `409`, reload and review the latest values before submitting again. When a settings write returns code `0` with `data.cache_status=pending`, retry only the cache refresh with `POST /admin/configs/refresh?key=site.name`. Omit `key` to refresh all settings.

### Audit logs and retention

- `GET /admin/operation-logs` and `GET /admin/login-logs` list admin operations and authentication events respectively. Append `/:id` for details or `/export/csv` for all matching summaries. Each export requires its own permission. CSV files omit request and response bodies and field changes.
- Log lists return the system time zone in `timezone`. Timestamps, calendar shortcuts, filters and exports use that zone. CSV timestamps include the UTC offset. Admin prepares each CSV in the system temporary directory before sending it. Allow enough disk space for large exports. Queries have a 150-second timeout, the write deadline is 175 seconds from export start, and the client waits 180 seconds. Configure the reverse proxy to allow at least 180 seconds.
- `start_time` and `end_time` accept RFC 3339 timestamps with offsets and system times in `YYYY-MM-DD` or `YYYY-MM-DD HH:mm:ss` format. The end includes the entire day or second. An explicit fraction specifies an exact inclusive cutoff. Invalid dates and reversed ranges return business code `10001` for both lists and exports.
- Filter operation logs by `config_key` for exact setting history. Switching between admin tabs preserves the filter. The audit log omits raw settings request bodies and masks passwords and identifiable sensitive values. If the changes exceed 48 KiB, the log keeps every changed key and marks truncated values. Stored settings retain their full values. If the keys alone cannot fit with truncation markers, the server rejects the entire batch. Submit smaller batches. Clearing or purging operations removes their setting history. Manual clearing stops at the highest operation log ID seen at the start. Later entries with higher IDs survive. Login events are retained separately.
- `GET /admin/operation-logs/retention/preview` counts operations eligible for deletion under the current database setting, including soft-deleted rows. Append `?days=30` to simulate a 30-day policy without changing settings or deleting data.

Set `log.operation_retain_days` to an integer from 0 to 3650. An absent or disabled setting or a value of 0 skips cleanup. The Worker reads the database before deleting any logs. A read failure or invalid value returns an error so the queue can retry.

### Typed Requests

The response format remains `{ code, message, data }`. [api-client.ts](web/admin/src/utils/api-client.ts) provides `ApiResponse<T>`, pagination types, and a common `ApiError` that distinguishes revision conflicts, validation, forbidden access, expired sessions, network failures, and server errors. User, role, menu, audit log, settings, and dictionary requests now have typed contracts. Pages can retain edits and show actionable errors. Run `npm test --prefix web/admin` with Node.js 22.6+ to check response and error handling.

### Dashboard and Task Operations

Signed-in users see their account, active roles, and most recent login. The service status and recent logins cards link to Task Operations and Login Logs when the corresponding menus are available. `GET /admin/dashboard` checks access to each source endpoint using the current roles. It omits sections without permission and lists any authorized sections that failed to load in `unavailable`.

| Source permission | Dashboard data |
| --- | --- |
| `system:operlog:list` | Visible operations and failures for the current day in the application time zone |
| `system:loginlog:list` | Five latest login attempts across accounts, including failures and excluding logouts |
| `ops:task:read` | Database, Redis, Worker and Scheduler status, plus pending, active, retry and archived counts |

Task Operations uses `GET /admin/tasks` and `GET /admin/tasks/failures` with `ops:task:read`. Opening the page or selecting Refresh reloads the data. Both endpoints are read-only and omit task payloads.

- **Overview** shows the pending count and longest wait per queue. An unpaused queue with pending, scheduled, aggregating, or retry tasks triggers a warning if no active Worker listens to it. For a warning on `low`, check that a Worker is online and its `task.queues` includes `low`.
- **Instances** shows Worker concurrency, queue subscriptions and active tasks reported by Asynq. The active count at the top comes from the queues. Worker details reflect the latest heartbeat and may lag behind. Scheduler sends a heartbeat on startup and every 10 seconds. It goes offline after 30 seconds without a heartbeat and unregisters on graceful shutdown. Only a confirmed enqueue updates the last dispatch time. Duplicate task IDs on other replicas leave it unchanged. The next run follows the cron expression and configured time zone.
- **Recent executions** lists the latest 100 attempts reported by Workers, counting each retry separately. Cleanup shows the actual deletion count or a specific reason for skipping a missing, disabled or zero-day policy. **Failed tasks** lists retry and archived tasks per queue with the failure reason, retry count and next attempt time.

Activity and execution history are reported asynchronously and each Redis key expires after seven days without updates. Redis outages or a full reporting buffer can leave gaps. Asynq continues to manage delivery, retries and consumption. If a dependency outage prevents authentication, check `GET /admin/ready`.

## Project Layout

Multiple services can import the repository-level `internal/` packages. Go limits imports of each service’s own `internal/` packages to that service’s directory tree. For example, only code under `apps/api` can import a package from `apps/api/internal`. [Go module layout](https://go.dev/doc/modules/layout)

```text
backplane/
├── Makefile                # development, checks, and operations
├── scripts/                # local processes, diagnostics, logs, and database backups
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
│   └── task/               # task types, schedule definitions, and execution history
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
        └── internal/       # app starts the consumer, handler cleans up audit logs
```

## Quality Checks

GitHub Actions runs CI on pushes to `main` and `2.0.0`, and on pull requests targeting either branch. The `1.0.0` archive retains its original files and does not follow main-branch changes. The workflow builds and tests each application independently, checks Compose, and verifies empty-database initialization, repeated migration runs, and the complete permission catalog on both MySQL and PostgreSQL. Admin HTTP acceptance tests share production assembly and check ordinary-role access, denied requests, persisted audit records, and agreement between Gin routes and `sys_api`. Scheduler integration tests use real Redis to verify concurrent submissions, late retries after completion, and the next day's occurrence. Only Admin requires the frontend built from `web/admin`. Run the frontend and Go checks from the repository root.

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

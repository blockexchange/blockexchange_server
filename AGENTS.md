# AGENTS.md

Guidance for coding agents working on the blockexchange server: a Go backend with an embedded Vue 3 webapp, which stores and serves Luanti schematics for the [blockexchange mod](https://github.com/blockexchange/blockexchange).

See [ARCHITECTURE.md](ARCHITECTURE.md) for the component diagram and what each package does.

## Layout

| Path | Contents |
|---|---|
| `main.go` | startup: config, db, IRC, router, jobs, graceful shutdown |
| `api/` | HTTP handlers, `routes.go` (all routes), `routes_legacy.go` (old url redirects), `middleware/` |
| `core/` | business logic (JWT, import/export, previews, media sync, wasm packs) |
| `db/` | repositories (`repositories.go`), `migrations/NN_name.up.sql` (embedded, run on startup) |
| `types/` | shared structs: DB models, API payloads, `config.go` (env vars) |
| `schematic/` | format codecs: `bx`, `worldedit`, `mtschem` |
| `parser/` | serialized mapblock parsing / patching |
| `jobs/` | background jobs (pglock-locked, mostly only with `EXECUTE_JOBS=true`) |
| `notify/` | ntfy + IRC notifications |
| `metrics/`, `monitoring/grafana/` | Prometheus metrics and the Grafana dashboard |
| `public/` | Vue 3 + TypeScript + vite webapp; `src/api/` is the API client, `src/components/pages/` the routed pages |
| `wasm/` | embedded Luanti wasm client runtime (see `wasm/README.md`) |
| `testutils/` | test helpers (DB setup, request builders, fixtures) |
| `dev/` | Luanti dev server config and mods (git submodules) |
| `plans/` | feature plans written before implementation |

## Build and run

```sh
git submodule update --init --recursive   # only needed for the Luanti dev / mod-test server
cd public && npm ci && npm run build && cd ..   # go:embed needs public/dist
docker compose up -d                      # postgres, vite dev server (:5173), go server (:8080), luanti (:30000/udp)
```

* The dev compose setup runs `go run .` with `WEBDEV=true` (serves `public/dist` from disk), `BLOCKEXCHANGE_TEST_DATA=true` (test users/tokens) and `DEFAULT_ROLE=ADMIN`.
* Restart the `blockexchange` container after Go changes; the frontend container rebuilds `public/dist` on change.
* `./psql.sh` opens a psql shell on the dev database.

## Tests and checks

Run these before you consider a change done; CI and the Dockerfile run the same ones:

```sh
go vet ./...
go test ./...                       # DB tests are skipped without PGHOST
cd public && npm run lint && npm run build   # build includes vue-tsc type checks
```

DB-backed tests need postgres:

```sh
docker compose up -d postgres
. ./test-env.sh && go test ./... -p 1
# or exactly like CI:
docker compose up --no-deps --exit-code-from integration-test integration-test
```

* Tests share one database (`testutils.CreateTestDatabase`), so run them with `-p 1` and don't assume an empty table. Create your own fixtures with unique names (see `testutils/schema.go`, `testutils/user.go`).
* Use `testify/assert`. API handler tests build requests with `testutils.CreateGETRequest` / `CreatePOSTRequest` and call the handler directly.
* Add tests next to the code (`foo.go` → `foo_test.go`) for new handlers, repositories and core logic.

## Conventions

* **New endpoint**: add the handler in `api/` and the route in `api/routes.go`. Wrap it in `api.Secure(...)` (login required) or `api.OptionalSecure(...)` (anonymous allowed); check ownership/admin permission in the handler. Add the client function to `public/src/api/*.ts` (`fetch_json<T>`) and the types to `public/src/api/types.ts`.
* **Schema changes**: add a new migration `db/migrations/NN_description.up.sql` with the next free number. Never edit an existing migration, and don't add down migrations. Update the model in `types/` and the repository in `db/`.
* **Config**: new env vars go into `types/config.go` and the env var list in `readme.md`.
* **Multiple instances**: the server can run as several instances on one database. Use pglock for jobs, postgres LISTEN/NOTIFY for cross-instance events (`db/schema_change_notifier.go`, `db/irc_relay.go`), and don't keep authoritative state in memory.
* **Mod compatibility**: the Luanti mod uses the `/api/token`, `/api/schema*`, `/api/schemapart*`, `/api/media/*` and export routes. Keep them backwards compatible, since deployed mods are not updated together with the server. The Luanti HTTP API only supports GET/POST/PUT/DELETE, which is why there are POST aliases such as `/api/schemapart/patch`.
* **Logging**: `logrus` with fields (`logrus.WithField(...)`). Errors go back to the client via `SendError` (`api/send.go`).
* **Comments**: short lowercase comments that explain *why*, matching the existing code.
* **Frontend**: Vue 3 SFCs with `<script setup lang="ts">`, Bootstrap 5 classes, Font Awesome icons. Pages are registered in `public/src/routes.ts`.

## Plans and commits

* Larger features start as a plan in `plans/<feature>.md` (context, decisions, backend/frontend steps), which is committed as `Plan: <summary>`.
* Commit messages: a short imperative subject line without a prefix (e.g. `Search schematics by size`), followed by a body that explains what changed and why.

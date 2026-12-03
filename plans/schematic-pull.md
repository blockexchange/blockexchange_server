# Schematic pull: mirror a region of a Luanti server into a schematic

## Context
Today a schematic changes only when someone pushes to it: in-game `/bx_sync`, Edit Online, or an upload. Some builds live on a Luanti server that has no blockexchange mod, or whose admins won't install it. This feature lets the owner of a schematic **pull** a region from such a server. A headless player, built on `luanti-client` (already used by `core/luanti_media_sync.go`), logs in, receives the map blocks around it and writes them into the schematic. A pull runs daily, or when the owner presses a button (one-hour cooldown).

Decisions:
- **Pull wins.** Other writes stay allowed. The next pull overwrites every part that differs from the remote.
- **The user creates the account.** The backend assigns the name: `bx_` plus 8 random `[a-z0-9]` characters, unique, never changeable. It also generates the password, which the owner can regenerate or replace. The pull client never registers (`Register: false`). The owner logs in once with these credentials, which creates the account. They place the player so it has a view of the region, then log out; Luanti saves the position. If the account is missing, the pull fails with a hint.
- The schematic is created as usual ("New schematic", `empty` template, matching size), and the pull source is set up on its detail page.

## 0. luanti-client fix (`/home/thomas/secure/luanti-client`)
`sendReady()` calls `SendPosition()` right after CLIENT_READY, and `posTick` sends the position every second. At that point `c.pos` is still zero, because `ToClientMovePlayer` has not arrived yet. On a server with anticheat off, this **teleports the carefully placed bot to 0,0,0**, and that position is saved.
- Fix: add a `posKnown` flag, set by `ToClientMovePlayer`. Until it is set, `SendPosition` does nothing (or only reports `WantedRange`/FOV, without moving the player).
- Add a test, tag `v0.1.3`, and bump `go.mod` here. `go mod tidy` also makes `github.com/luanti-golang/mapparser` a direct dependency.

## 1. DB: migration `db/migrations/27_schema_pull.up.sql`
Use the next free number; renumber if the sharing or live migrations land first.

Table `schema_pull`:

| column | type / notes |
|---|---|
| `schema_uid` | pk, FK schema, on delete cascade |
| `hostname` | varchar(253) |
| `port` | int |
| `pos_x`, `pos_y`, `pos_z` | int: world position of the schematic origin (pos1) |
| `username` | varchar(20), unique |
| `password` | varchar(64) |
| `enabled` | bool, default true: daily schedule on/off |
| `last_started` | bigint |
| `last_finished` | bigint |
| `last_success` | bool |
| `last_message` | text |

- **Types:** `types/schema_pull.go` (`SchemaPull`, gorm tags like `types/luanti_media_connection.go`).
- **Repository:** `db/schema_pull.go`, following `db/luanti_media_connection.go`. Methods: `GetBySchemaUID`, `Create`, `Update`, `Delete`, `SetPassword`, `MarkStarted`, `UpdateStatus` (only the `last_*` fields), and `GetDue(before int64)` (enabled, `last_started < before`). Register it in `db/repositories.go`.

## 2. Core: `core/schema_pull.go`
- **Credentials:** `NewPullUsername()` returns `bx_` plus 8 characters from `crypto/rand`. `Create` retries when the unique constraint conflicts. `NewPullPassword()` returns 16 alphanumeric characters.
- **Address check** (the hostname is supplied by users, so guard against SSRF):
  - Resolve the hostname at run time and reject loopback, private, link-local and unspecified IPs.
  - Dial the resolved IP, not the name, so DNS rebinding can't get around the check.
  - A new config flag in `types.CreateConfig`, e.g. `BLOCKEXCHANGE_PULL_ALLOW_PRIVATE`, allows private addresses for dev and tests.
- **`fetchPullBlocks(ctx, pull, wanted map[V3S16]bool)`**, modeled on `fetchLuantiMedia`:
  - Client config: `Register: false`, `RequestMedia: false`, `ViewRange: 16`. The server caps this with `max_block_send_distance`.
  - Handlers: `ToClientHello` captures the serialization version. `ToClientBlockData` copies data only for blocks in `wanted`, which bounds memory.
  - After `Connect`, wait until every wanted block has arrived, or no new wanted block has arrived for 15s, or the overall timeout of 2 min. Then `Close`.
  - `client.ErrNotRegistered` becomes "account `bx_…` does not exist: log in once with these credentials and place the player".
  - Decode the blocks with `mapparser.ParseNetwork(serVer, data)` into `types.MapBlock`, with names from `mapdump.Names(c.NodeDefs())`.
- **`buildPullParts(schema, pos1, blocks map[V3S16]*types.MapBlock, names)`** works on decoded blocks, so it can be unit-tested:
  - Loop over every part offset (step 16, size `min(16, size-offset)`, like `GenerateTemplateParts` in `core/schema_template.go`).
  - A part is built only if **all** map blocks covering its world range arrived. pos1 need not be aligned to 16, so one part can span up to 8 blocks.
  - A part is skipped (counted as missing) if it contains `ignore` or a content id without a definition.
  - Copy node names into `NodeMapping` with ids in first-seen order, plus `param1` and `param2`. Copy `Fields` and `Inventory` into `parser.Metadata` under keys `(x,y,z)` relative to the part. Private metadata fields and timers are not sent over the network, so they are lost; the UI says so.
- **`(c *Core) RunSchemaPull(pull)`:**
  - Take the pglock `schema-pull-<uid>` with `FailIfLocked`, returning `ErrSchemaPullRunning`. Then `MarkStarted` and fetch.
  - For each built part:
    - load the stored part (`GetBySchemaUIDAndOffset`) and compare it by meaning, using a new `parser.PartsEqual` (node names per position, params, metadata);
    - if it is equal, skip it;
    - if nothing is stored and the new part is air-only, skip it;
    - otherwise write it with `SchemaPartRepo.UpdateWithNextMtime`, **one call per part** (by-mtime paging needs an mtime unique per part).
    - Air parts overwrite stored parts instead of deleting them, so synced clients see the change.
  - If anything changed, replace the schema mods using `modnamesFromParts` and the same repo calls as `UpdateSchemaMods` in `api/schema_mods.go`. Then `SchemaRepo.CalculateStats`, and set `Complete = true` if needed. The previews job picks up the new mtime by itself.
  - `UpdateStatus` with a message such as "updated 12 of 64 parts, 3 parts not received (move the player closer or face the region)".
- **`SyncDueSchemaPulls()`** runs `GetDue(now - 24h)` and then `RunSchemaPull` for each one, with errors handled per pull (see `SyncDueLuantiMediaConnections`).

## 3. API: `api/schema_pull.go`, routes in `api/routes.go` next to `/api/schema/{schema_uid}/…`
All routes are `api.Secure`, with ownership checked by `loadOwnedSchema(w, ctx, uid, true)` (owner or admin).

| route | behavior |
|---|---|
| `GET /api/schema/{uid}/pull` | config including username and password (owner only, needed for copying), 404 if not set up |
| `PUT /api/schema/{uid}/pull` | body `{hostname, port, pos_x, pos_y, pos_z, enabled}`. Creates the config, generating username and password, or updates it. `username` and `password` in the body are ignored |
| `POST /api/schema/{uid}/pull/password` | body `{password}`: empty generates a new one, otherwise 1–64 printable characters |
| `DELETE /api/schema/{uid}/pull` | removes the config |
| `POST /api/schema/{uid}/pull/run` | 429 with the seconds left if `now - last_started < 1h`; 409 if a pull is running; otherwise starts `RunSchemaPull` in a goroutine and returns 202 with the config |

Validation:
- `hostname`: no scheme or path, at most 253 characters;
- `port`: 1–65535;
- `pos1` and `pos1 + size - 1` within ±31000;
- the address check runs on save as well, for early feedback.

## 4. Job and metrics
- `jobs/jobs.go`: add `go schemaPulls(c, repos.PGLock)` using `runLocked(pgl, "schema-pull", time.Hour, …)`, which calls `c.SyncDueSchemaPulls()`, in the same style as `syncLuantiMedia`.
- `metrics`: counter `SchemaPullRuns{result=ok|error}` and counter `SchemaPullPartsUpdated`.

## 5. Frontend (`public/src`)
- `api/types.ts`: `SchemaPull`. New client `api/schema_pull.ts` (get, save, set_password, remove, run).
- New `components/schemadetail/SchemaPull.vue`, a card for the owner in edit mode in `components/schemadetail/SchemaDetail.vue` (next to `SchemaModDependencies`):
  - **Form:** host, port, origin x/y/z, and a "daily" switch. The region pos1–pos2 is shown, computed from the schematic size.
  - **Credentials:** the username is read-only with a copy button. The password is masked, with show, copy, regenerate and set-custom actions. A "copy all" button copies `host:port / name / password`.
  - **Instructions:**
    1. Log in to `host:port` with these credentials.
    2. Stand within about 150 nodes of the region (the server's `max_block_send_distance` is 12 blocks by default), facing it with nothing in between, because of server-side occlusion culling.
    3. Log out.
    4. Press "Pull now".
    - Private node metadata isn't transferred.
  - **Status:** last run time, success or error badge, message.
    - "Pull now" is disabled with a countdown during the cooldown.
    - While `last_started > last_finished`, poll every 3s.

## 6. Tests
- `db/schema_pull_test.go`: CRUD, unique username, cascade when the schema is deleted, `GetDue`.
- `core/schema_pull_test.go`, building `types.MapBlock` values by hand:
  - an unaligned pos1 spanning several blocks maps to the right part nodes;
  - a missing block skips only the affected parts;
  - metadata keys are relative to the part;
  - an air-only new part is skipped when nothing is stored;
  - an unchanged part is not rewritten (mtime unchanged);
  - a changed part is written.
  - Also unit tests for `parser.PartsEqual`, the username format (`^bx_[a-z0-9]{8}$`), and the address check.
- `api/schema_pull_test.go`, in the style of `api/wasm_state_test.go`:
  - owner versus stranger (403), and 401 without a token;
  - a username in the PUT body is ignored and stays `bx_…`;
  - password regenerate and set;
  - run returns 429 within the cooldown and 409 while locked;
  - validation errors, including a private address when it isn't allowed.

## Verification
- In `luanti-client`: `go test ./...`. Manually, a bot placed far from 0,0,0 keeps its position after a connect and disconnect, with `disable_anticheat = true`.
- In `blockexchange_server`: run `go test ./db/... ./core/... ./api/...` with the test DB from `test-env.sh`, then `go vet ./...`, then `cd public && npm run build`.
- End to end:
  1. Start the luanti-client dev server (`docker compose up -d` in `/home/thomas/secure/luanti-client`) and run the blockexchange server locally with private addresses allowed.
  2. Create an empty 32×16×32 schematic and configure the pull with `localhost:30000` and an origin.
  3. Log in with the generated credentials using a real Luanti client, build something in the region, place the player and log out.
  4. Press "Pull now". The status should report the updated parts, the 3D view and previews show the build, and a second pull within the hour gets 429.
  5. Change a few nodes, clear `last_started` in the DB, and pull again: only the changed parts get a new mtime.

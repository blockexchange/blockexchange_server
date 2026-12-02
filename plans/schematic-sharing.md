# Schematic sharing: collaborators and anonymous edit links

## Context
Anyone can already view any schematic, and the Share button already copies a public link. What's missing is a way to let other people **edit** a schematic. Today every write check is "owner (or admin)": `api/util.go` `loadOwnedSchema`, `api/wasm_pack.go` `loadWasmSchema`, and in the mod `provision.lua` and `sync/store.lua` `can_write`.

What the user decided:
1. **Collaborators.** The owner adds registered users by username. They can change the blocks: in-game sync and uploads, and Edit Online with their own saved player state. Metadata stays owner/admin only: name, description, license, tags, collection, delete, dependencies, view camera, and managing sharing.
2. **Anonymous edit links.** The owner creates secret links that can be revoked and can expire. Anyone with the link gets an Edit Online session for that one schematic, and their player state isn't saved. Revoking a link takes effect right away, even for tokens already issued.
3. **The mod gets updated** so collaborators and edit-link tokens can sync and provision. The API version goes from 1.7 to 1.8.

## Server

### 1. Migration `db/migrations/27_schema_sharing.up.sql`
- `schema_collaborator(schema_uid FK schema cascade, user_uid FK public.user cascade, created bigint, pk(schema_uid,user_uid))`, plus an index on user_uid.
- `schema_edit_link(uid uuid pk default gen_random_uuid(), schema_uid FK cascade, secret varchar(64) unique, name varchar(128) default '', created bigint, expires bigint null, last_used bigint null)`, plus an index on schema_uid.
- The secret is stored in plain text so the owner can copy the link again later. Access tokens are stored the same way.

### 2. Types and repositories (follow the pattern in `db/schema_wasm_state.go`)
- `types/schema_collaborator.go` (with a list view that includes `Username`) and `types/schema_edit_link.go` (with a `Valid(now)` method).
- `db/schema_collaborator.go`: Add (on conflict do nothing), Remove, Exists, ListBySchema (joined with usernames), ListSchemaUIDsByUser.
- `db/schema_edit_link.go`: Create, GetByUID, GetBySecret, ListBySchema, Delete(schema_uid, uid), Touch(uid).
- Register both in `db/repositories.go` and add db tests, including the cascades.

### 3. Auth (`types/jwt.go`, `core/jwt.go`, `api/secure.go`, `api/login.go`)
- New claims `SchemaUID` and `EditLinkUID` (both omitempty), plus `IsEditLink()`.
- `core.CreateEditLinkJWT(link, d)`: Username "guest", UserUID empty, no permissions, lifetime min(24h, the link's expiry).
- Generate secrets with `crypto/rand` (32 bytes, hex or base64url), **not** `core.CreateToken`, which uses math/rand.
- Move the token parsing into a shared `authenticate(r)`. For edit-link claims it loads the link by uid on **every request** and requires that the link exists, its schema matches, and it hasn't expired; otherwise 401. `SecureContext` gets an `EditLink` field.
  - `Secure` rejects edit-link tokens with 403, which protects stars, access tokens, CreateSchema, import and media.
  - A new `SecureEdit` wrapper accepts them.
  - `OptionalSecure` treats them as anonymous, and `OptionalSecureEdit` accepts them.
- `GetLogin`: today it answers `null` for an empty UserUID, which the mod reads as an invalid token. Add a branch for edit-link tokens: if the DB check passes, return the claims (no renewal, no cookie); otherwise 401. Also return 401 for expired JWTs instead of a generic error.

### 4. Access helpers (`api/util.go`)
- `schemaAccess(ctx, schema)` returns `{owner, admin, collaborator, edit_link, edit, manage}`. `edit` means owner, admin, collaborator, or an edit link for this schema. `manage` means owner or admin, never an edit link.
- `loadEditableSchema(w, ctx, uid)` goes next to `loadOwnedSchema`.
- For non-owners, reject parts outside the schematic bounds or not aligned to 16, to block storage abuse.

### 5. Switch the block-content endpoints to `loadEditableSchema`
- Through `SecureEdit`: `POST /api/schemapart`, `PATCH /api/schemapart`, `POST /api/schemapart/patch`, `POST /api/schema/{uid}/update` and `POST /api/schema/{uid}/mods/update`. The mod's push in `sync/push.lua` calls the last two, and admins can now push too.
- Through `Secure`: `/screenshot/update`, the `/wasm/state` GET/PUT/DELETE (state stays per user), and `GET /dependency` (read only).
- Unchanged, still owner/admin: metadata, tags, view camera, delete, dependency writes, and `POST /mods` (the initial save).
- mtime and the long-poll notifications already happen in `UpdateWithNextMtime`, so other synced clients pick up the changes.

### 6. New endpoints (`api/schema_collaborator.go`, `api/schema_edit_link.go`, wired in `api/routes.go`)
- Writes require MANAGEMENT plus `loadOwnedSchema(..., true)`.
- `GET|POST {username}` on `/api/schema/{uid}/collaborators` (404 for an unknown user, 400 for the owner, at most 50), and `DELETE /api/schema/{uid}/collaborators/{user_uid}`.
- `GET|POST {name, expires}` on `/api/schema/{uid}/edit-links` (at most 20), and `DELETE .../edit-links/{uid}`.
- `POST /api/edit-link/resolve {secret}` needs no auth and returns `{schema, username, expires}` or 404. The secret goes in the body so it never shows up in logged paths (`api/middleware/logging.go` logs `URL.Path`).
- `GET /api/schema/{uid}/access` (`OptionalSecureEdit`) returns `SchemaAccess` plus `owner_name`. The frontend and the mod both use it.
- `GET /api/schema/shared` (Secure) lists the schematics the caller collaborates on.

### 7. Edit Online (`api/wasm_pack.go`, `api/wasm_ws.go`, `core/wasm_config*.go`)
- `loadWasmSchema` also takes `r`:
  - If `?edit_link=SECRET` is present, the link must be valid for this schematic, which gives edit mode. If it isn't valid the server answers 403 rather than falling back to play mode.
  - Otherwise `edit = schemaAccess(ctx).edit`, so collaborators qualify.
- This applies to the pack, builtin, config and ws routes. The browser never holds the guest JWT, so the secret travels as a query parameter.
- `GetWasmConfigPack` in link mode:
  - mints the guest JWT
  - sets `save_player_state=false`
  - starts at the view camera, like play mode
  - updates the link's `last_used`
- `WasmConfigPack` gets a separate `savePlayerState bool` parameter. Today it is derived from `token != ""`.

### 8. API version 1.8 in `api/info.go`, and tests
- Collaborator CRUD, including the 403 for non-owners and the MANAGEMENT requirement.
- Edit-link CRUD, resolve and expiry.
- Schemapart, update and mods/update:
  - a collaborator gets 200 and a stranger 403
  - a link token gets 200 on its own schematic and 403 on another
  - after revoke or expiry it gets 401
- A link token gets 403 on star, accesstoken and `POST /api/schema`.
- `GetLogin` with a link token.
- `wasm_pack_test`: link mode embeds a guest token with `save_player_state:false`, and a revoked link gets 403.
- `wasm_ws_test` accepts `?edit_link`.
- `wasm_state`: each collaborator has their own state.
- `core/jwt_test` round-trips the guest claims.
- Follow the patterns in `api/wasm_state_test.go` and `api/schema_mod_dependency_test.go`.

## Frontend (`public/src`)
- `api/types.ts` gets the new types. New clients `api/schema_collaborator.ts` and `api/schema_edit_link.ts`, and `schema_access()` goes in `api/schema.ts`.
- `components/pages/SchemaDetail.vue`:
  - When logged in, load the access info.
  - Split `allow_edit` into `allow_manage` (the current owner/admin tools) and `allow_edit_blocks` (the Edit Online button and loading the dependencies).
  - Pass both to `components/schemadetail/SchemaDetail.vue` and show a "Collaborator" badge.
- New `components/schemadetail/SchemaCollaborators.vue` for the owner: a list, adding by username (checked with `POST /api/user-search`), and removing.
- New `components/schemadetail/SchemaEditLinks.vue`:
  - create a link with a name and an expiry (never, 1d, 7d or 30d)
  - show `${origin}/wasm/#/edit/${secret}` with `ClipboardCopy.vue`, plus when it was created, when it expires and when it was last used
  - revoke behind a `ModalPrompt.vue` confirmation
  - warn that guest edits can't be traced back to a person, and when the schematic has no dependencies
- `routes.ts`: add `/edit/:edit_link`, loading `SchemaEditOnline` in the isolated `/wasm/` document. The secret stays in the hash, so it is never sent to the server as a path or Referer.
- `components/pages/SchemaEditOnline.vue`:
  - New `edit_link` prop. When it's set: resolve the link, set `editing=true`, append `?edit_link=` to the pack, config and builtin URLs and to `proxy_url`, hide "Start fresh", and show a guest banner.
  - Without a link, `editing` comes from `schema_access().edit` instead of comparing the owner on the client.
  - If the logged-in user already has edit access, redirect them to `/online` so their state gets saved.
- Optional: a "Shared with me" list on the starred or profile page, using `/api/schema/shared`.

## Mod (`/home/thomas/git/blockexchange`)
The local checkout is on the stale `sync-autopull-longpoll` branch (api 1.5). Branch from **origin/master** instead, which is at api 1.7 with the player state. Edit Online clones the mod from GitHub master and caches it for about 10 minutes, so the change only takes effect once it is merged.
- `api/info.lua`: `supports_schema_access = supports_minor_version(8, ...)`.
- New `api/access.lua`: `get_schema_access(token, uid)`.
- New `blockexchange.check_write_access(token, schema)` returns a promise of `{writable, owner_name}`, decided in this order:
  1. the owner's uid matches → writable, no request
  2. guest token → `claims.schema_uid == schema.uid`
  3. server is 1.8 or newer → the access call
  4. older server → false, which is today's behavior
- `sync/store.lua` `can_write` has to stay synchronous because formspecs call it. It returns true for the owner, for a guest token whose `claims.schema_uid == entry.schema_uid`, or when the cached `entry.write_uid == claims.user_uid`.
  - Refresh the cached value when an entry is created or linked, in the join hook in `util/token.lua`, and after `/bx_login`.
  - On a 403 from a push, clear `write_uid`, turn off autosave and tell the player.
- `provision.lua`:
  - replace the owner check with `check_write_access`
  - set `owner = owner_name`
  - pass `write_uid` into the sync entry
  - never save the player state for a guest token
- `sync/ui.lua`: compute `can_write` asynchronously before rendering, and change the label to "you can edit this schematic".
- `commands/sync.lua`: change the message to "you don't have write access".
- `commands/user.lua`: show "guest session for schematic X".
- `/bx_save` refuses early with a guest token.
- mtt tests:
  - `can_write` with fake tokens (`parse_token` doesn't check the signature)
  - stub the access call in `provision_spec`
  - skip the tests that need 1.8 when the server is older

## Rollout
1. Server and frontend. Old mods keep working through the owner compare.
2. Merge the mod to master.

Until step 2, collaborator and guest sessions load in Edit Online, but provisioning fails with "not the owner".

## Verification
- `go test ./...` with the test DB (`test-env.sh` / docker-compose), and `npm run build` plus lint in `public/`.
- Manually with `docker compose up`, using two accounts:
  - User B is added as a collaborator. B sees Edit Online, edits and saves, and A's view gets the new mtime. B can't rename or delete.
  - Create an edit link and open `/wasm/#/edit/<secret>` in a private window. Place blocks, and check the change persists after a reload. Revoke the link: pushes now fail (401) and a reload shows "link invalid".
- Mod: run the mtt tests (`docker-compose` in the mod repo). Then in game, `/bx_login` as the collaborator and sync a region of A's schematic.

# Schematic sharing: collaborators

## Context
Anyone can already view any schematic, and the Share button already copies a public link. What's missing is a way to let other people **edit** a schematic. Today every write check is "owner (or admin)": `api/util.go` `loadOwnedSchema`, `api/wasm_pack.go` `loadWasmSchema`, and in the mod `provision.lua` and `sync/store.lua` `can_write`.

What the user decided:
1. **Collaborators.** The owner adds registered users by username. They can change the blocks: in-game sync and uploads, and Edit Online with their own saved player state. Metadata stays owner/admin only: name, description, license, tags, collection, delete, dependencies, view camera, and managing sharing.
2. **The mod gets updated** so collaborators can sync and provision. The API version goes from 1.7 to 1.8.

## Server

### 1. Migration `db/migrations/27_schema_sharing.up.sql`
- `schema_collaborator(schema_uid FK schema cascade, user_uid FK public.user cascade, created bigint, pk(schema_uid,user_uid))`, plus an index on user_uid.

### 2. Types and repository (follow the pattern in `db/schema_wasm_state.go`)
- `types/schema_collaborator.go`, with a list view that includes `Username`.
- `db/schema_collaborator.go`: Add (on conflict do nothing), Remove, Exists, ListBySchema (joined with usernames), ListSchemaUIDsByUser.
- Register it in `db/repositories.go` and add db tests, including the cascades.

### 3. Access helpers (`api/util.go`)
- `schemaAccess(ctx, schema)` returns `{owner, admin, collaborator, edit, manage}`. `edit` means owner, admin or collaborator. `manage` means owner or admin.
- `loadEditableSchema(w, ctx, uid)` goes next to `loadOwnedSchema`.
- For non-owners, reject parts outside the schematic bounds or not aligned to 16, to block storage abuse.

### 4. Switch the block-content endpoints to `loadEditableSchema`
- `POST /api/schemapart`, `PATCH /api/schemapart`, `POST /api/schemapart/patch`, `POST /api/schema/{uid}/update` and `POST /api/schema/{uid}/mods/update`. The mod's push in `sync/push.lua` calls the last two, and admins can now push too.
- Also `/screenshot/update`, the `/wasm/state` GET/PUT/DELETE (state stays per user), and `GET /dependency` (read only).
- Unchanged, still owner/admin: metadata, tags, view camera, delete, dependency writes, and `POST /mods` (the initial save).
- mtime and the long-poll notifications already happen in `UpdateWithNextMtime`, so other synced clients pick up the changes.

### 5. New endpoints (`api/schema_collaborator.go`, wired in `api/routes.go`)
- Writes require MANAGEMENT plus `loadOwnedSchema(..., true)`.
- `GET|POST {username}` on `/api/schema/{uid}/collaborators` (404 for an unknown user, 400 for the owner, at most 50), and `DELETE /api/schema/{uid}/collaborators/{user_uid}`.
- `GET /api/schema/{uid}/access` (`OptionalSecure`) returns `SchemaAccess` plus `owner_name`. The frontend and the mod both use it.
- `GET /api/schema/shared` (Secure) lists the schematics the caller collaborates on.

### 6. Edit Online (`api/wasm_pack.go`)
- `loadWasmSchema` sets `edit = schemaAccess(ctx).edit`, so collaborators qualify. This applies to the pack, builtin, config and ws routes.
- Player state is saved per user as today, so each collaborator keeps their own.

### 7. API version 1.8 in `api/info.go`, and tests
- Collaborator CRUD, including the 403 for non-owners and the MANAGEMENT requirement.
- Schemapart, update and mods/update: a collaborator gets 200 and a stranger 403; after removal the former collaborator gets 403.
- `wasm_pack_test`: a collaborator gets edit mode, a stranger play mode.
- `wasm_state`: each collaborator has their own state.
- Follow the patterns in `api/wasm_state_test.go` and `api/schema_mod_dependency_test.go`.

## Frontend (`public/src`)
- `api/types.ts` gets the new types. New client `api/schema_collaborator.ts`, and `schema_access()` goes in `api/schema.ts`.
- `components/pages/SchemaDetail.vue`:
  - When logged in, load the access info.
  - Split `allow_edit` into `allow_manage` (the current owner/admin tools) and `allow_edit_blocks` (the Edit Online button and loading the dependencies).
  - Pass both to `components/schemadetail/SchemaDetail.vue` and show a "Collaborator" badge.
- New `components/schemadetail/SchemaCollaborators.vue` for the owner: a list, adding by username (checked with `POST /api/user-search`), and removing.
- `components/pages/SchemaEditOnline.vue`: `editing` comes from `schema_access().edit` instead of comparing the owner on the client.
- Optional: a "Shared with me" list on the starred or profile page, using `/api/schema/shared`.

## Mod (`/home/thomas/git/blockexchange`)
The local checkout is on the stale `sync-autopull-longpoll` branch (api 1.5). Branch from **origin/master** instead, which is at api 1.7 with the player state. Edit Online clones the mod from GitHub master and caches it for about 10 minutes, so the change only takes effect once it is merged.
- `api/info.lua`: `supports_schema_access = supports_minor_version(8, ...)`.
- New `api/access.lua`: `get_schema_access(token, uid)`.
- New `blockexchange.check_write_access(token, schema)` returns a promise of `{writable, owner_name}`, decided in this order:
  1. the owner's uid matches → writable, no request
  2. server is 1.8 or newer → the access call
  3. older server → false, which is today's behavior
- `sync/store.lua` `can_write` has to stay synchronous because formspecs call it. It returns true for the owner, or when the cached `entry.write_uid == claims.user_uid`.
  - Refresh the cached value when an entry is created or linked, in the join hook in `util/token.lua`, and after `/bx_login`.
  - On a 403 from a push, clear `write_uid`, turn off autosave and tell the player.
- `provision.lua`:
  - replace the owner check with `check_write_access`
  - set `owner = owner_name`
  - pass `write_uid` into the sync entry
- `sync/ui.lua`: compute `can_write` asynchronously before rendering, and change the label to "you can edit this schematic".
- `commands/sync.lua`: change the message to "you don't have write access".
- mtt tests:
  - `can_write` with fake tokens (`parse_token` doesn't check the signature)
  - stub the access call in `provision_spec`
  - skip the tests that need 1.8 when the server is older

## Rollout
1. Server and frontend. Old mods keep working through the owner compare.
2. Merge the mod to master.

Until step 2, collaborator sessions load in Edit Online, but provisioning fails with "not the owner".

## Verification
- `go test ./...` with the test DB (`test-env.sh` / docker-compose), and `npm run build` plus lint in `public/`.
- Manually with `docker compose up`, using two accounts: user B is added as a collaborator. B sees Edit Online, edits and saves, and A's view gets the new mtime. B can't rename or delete. After A removes B, B's pushes fail with 403.
- Mod: run the mtt tests (`docker-compose` in the mod repo). Then in game, `/bx_login` as the collaborator and sync a region of A's schematic.

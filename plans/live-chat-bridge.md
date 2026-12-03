# Live chat bridge + remote player presence for synced schematics

## Context
Several Luanti servers can link a region to the same schematic with `/bx_sync`, and edits already flow between them through autosave, auto-pull and the `/api/schema/mtimes?wait=` long poll. The players building together cannot talk to or see each other. This change adds:
- a **chat bridge**: players standing inside a synced region chat with the players in the same schematic on other servers;
- **presence**: each server reports where its players are, relative to the schematic origin. Other servers show them as translucent "ghost" entities with a nametag.

Decisions made:
- **Chat is opt-in per Luanti server.** The chat bridge stays off until the server admin sets `blockexchange.live_chat = true` in `minetest.conf`. Presence (ghosts) does not depend on it and stays on by default. A server with chat off never sends its players' chat and never shows remote chat; the other servers see nothing from it.
- **Region chat.** When chat is enabled, normal chat from a player inside a synced region is relayed, and local chat still works. Remote messages go to players inside the region. `/bx_chat` also works from anywhere.
- **Any logged-in user** may join. This can be narrowed to edit access once `plans/schematic-sharing.md` lands.
- **Ghost entity** is the presence visual built now. The other visuals are proposals (last section).

The server transport reuses Postgres LISTEN/NOTIFY, like `db/schema_change_notifier.go` and `db/irc_relay.go`, so it works across server nodes. The mod only has HTTP, so the API is a long-poll endpoint.

## Server (blockexchange_server)

### DB
- **Migration** `db/migrations/27_schema_live.up.sql`. Renumber it if the sharing migration lands first.
  - `schema_presence`: primary key (`schema_uid`, `instance`, `playername`). Other columns: `user_uid`, `server_name`, `x,y,z` real (relative to the origin), `yaw`, `pitch`, `updated` bigint (ms). Index on (`schema_uid`, `updated`). FK to schema with on delete cascade.
  - `schema_chat`: `id` bigserial pk, `schema_uid` (FK, cascade), `user_uid`, `instance`, `server_name`, `playername`, `message`, `created`. Index on (`schema_uid`, `id`).
- **Types** in `types/schema_live.go`: `SchemaPresence`, `SchemaChatMessage`.
- **Repository** `db/schema_live.go` (`SchemaLiveRepository`), following `db/schema_wasm_state.go` (`clause.OnConflict` upsert):
  - `UpsertPresence(list)` and `GetPresence(schema_uid, since_ms)`.
  - `RemovePresence(schema_uid, instance, names)`.
  - `AddChat(msgs)`: inserts, then `pg_notify`.
  - `GetChatSince(schema_uid, id, limit)` and `LatestChatID(schema_uid)`.
  - `Prune()`: drops presence older than 1 min and chat older than 7 days. It runs on every Nth insert or from the existing worker loop.
- **Generalize the notifier.** `SchemaChangeNotifier` gets a `channel` field, set by `NewSchemaNotifier(channel)`, and `Listen` uses `n.channel`. The existing `SchemaChanges` keeps `bx_schema_mtime`. A new `Repositories.SchemaLive` listens on `bx_schema_live`, with the schema uid as payload. Wire it in `db/init.go:83-92` and `db/repositories.go`.

### API
`POST /api/schema/{schema_uid}/live?wait=N`, registered as `api.Secure(api.SchemaLive)` in `api/routes.go` next to the other `/api/schema/{schema_uid}/…` routes. The handler goes in the new file `api/schema_live.go`.

Request:
```json
{ "instance": "<random hex id of the luanti server>", "server_name": "My Server",
  "chat_since": 123,
  "players": [{"name":"alice","x":12.5,"y":3,"z":-4,"yaw":1.2,"pitch":0}],
  "left": ["bob"],
  "messages": [{"name":"alice","text":"hi"}] }
```
- `chat_since` is null on the first request. The response then carries only the latest `chat_id`, with no backlog.
- A mod with chat disabled leaves out `chat_since` and `messages` altogether. The server then returns no `messages` and no `chat_id`, and new chat does not end its wait early (step 4); only presence changes do.

Response:
```json
{ "chat_id": 130, "messages": [{"id":..,"server_name":..,"playername":..,"username":..,"message":..,"created":..}],
  "players": [{"server_name":..,"username":..,"name":..,"x":..,"y":..,"z":..,"yaw":..,"pitch":..,"updated":..}] }
```
- Players and messages from the caller's own `instance` are left out.

Steps:
1. Validate the input:
   - the uid is a uuid and the schema exists (404 otherwise);
   - `instance` is at most 32 hex characters, `server_name` at most 64 characters;
   - at most 32 players and at most 5 messages, each at most 256 characters;
   - control characters and the Luanti escape `\x1b` are stripped from names, server names and text;
   - coordinates must lie within the schematic size plus a 32-node margin, otherwise they are dropped.
2. Upsert the presence, delete the `left` entries and insert the messages. Messages carry `user_uid` from the claims, so the account is logged and shown.
3. Notify `bx_schema_live` if anything changed: new messages, joins or leaves, or a position change.
4. If new chat exists after `chat_since` (only when the request carries `chat_since`), or `wait` is 0, respond right away. Otherwise subscribe before reading, then wait up to `min(wait, MaxSchemaLiveWait = 10s)` for a notify, with a short debounce of 250ms. This is the same shape as `GetSchemaMtimes` in `api/schema.go:64-140`.
   - The waiters are capped like `MaxSchemaMtimesWaiters`.
   - When the cap is hit, the handler responds immediately and the mod falls back to a 2s poll.
5. Presence in the response means rows `updated` within the last 15s.

- Bump `api/info.go` `VersionMinor` with the comment `// 1.x: live chat and presence (/api/schema/{uid}/live)`. That is 1.8, or 1.9 if sharing ships first.
- Metrics: add a `SchemaLiveWaiters` gauge next to `metrics.SchemaMtimeWaiters`.

### Tests
- `db/schema_live_test.go` covers the upsert and read of presence with its time window, chat-since ordering and limit, and pruning.
- `api/schema_live_test.go`, in the style of `api/wasm_state_test.go`, covers:
  - instance A posts a message and instance B receives it with the username filled in;
  - A does not get its own message or its own presence back;
  - the first request returns only `chat_id`;
  - a request without `chat_since` gets no messages and no `chat_id`, and a chat post does not wake it early;
  - a waiting request is woken by a post. Call `Notify` directly if LISTEN isn't available in the test.
  - input that is too long or out of bounds is rejected or dropped;
  - a missing token gives 401.

## Mod (blockexchange)

### Files
- **`api/live.lua`**: `blockexchange.api.live(token, schema_uid, body, wait)`. It uses `Promise.json(Promise.http(...))` with `timeout = wait + 15`, following `wait_schema_mtimes` in `api/schema.lua:64`. Add `supports_live()` via `supports_minor_version(<minor>, "live")` in `api/info.lua`, and load the file in `init.lua:41-50`.
- **`sync/live.lua`**: the bridge loop, in namespace `blockexchange.sync.live`.
  - **Identity:**
    - `instance` is random hex, kept in mod storage under `live_instance`.
    - `server_name` comes from the setting `blockexchange.server_name`, falling back to `server_name`, then to `"luanti"`.
  - **Worker:**
    - `core.after(1)` worker. Each tick it groups the online players by `sync.get_at(player:get_pos())` into players per active entry.
    - An entry is **active** when at least one local player is inside it. Then it has one request in flight at a time, with `wait = 8`.
    - When the last local player leaves, it sends a final request with `left = {...}` and `wait = 0`, and stops. Idle regions cost no requests.
    - On errors it backs off exponentially from 2s to 60s, like `autopull.lua`.
    - On older servers it is disabled and logs once.
  - **Token:** the token of `entry.playername`, read from `player_settings`. If that is missing, the token of any player inside the region who has one. If there is still none, the entry stays inactive and the HUD says so.
  - **Positions:** relative to `entry.pos1`. Reported players are the players inside the entry. When remote players are visible, a player who moved (more than 0.3 nodes, or a turn) cuts the in-flight long poll short by issuing the next request without wait as soon as the current one returns. Movement is sent at most once per second.
  - **Chat toggle:** `blockexchange.sync.live.chat_enabled` is read once at load from `core.settings:get_bool("blockexchange.live_chat", false)`. When it is false, requests carry no `chat_since` or `messages` and incoming messages are ignored.
  - **Incoming messages** (chat enabled only) go to every local player inside the entry: `core.chat_send_player(name, core.colorize("#8cf", "[bx] <" .. playername .. "@" .. server_name .. "> ") .. text)`. The account username is written to the log.
  - **Incoming presence** goes to `blockexchange.sync.ghosts.update(entry, players)`.
- **Chat hook** (in `sync/live.lua`): `core.register_on_chat_message(name, msg)`, registered only when `blockexchange.live_chat` is true.
  - If the player is inside an active entry, the message is queued for that entry with `core.strip_colors` applied and truncated to 256 characters.
  - The hook returns `false`, so normal local chat is unchanged.
  - Messages starting with `/` are skipped.
  - It is limited to 5 queued messages per entry, and a full queue drops messages with a notice to the player.
- **`commands/chat.lua`**: `/bx_chat [<sync id>] <message>`, privilege `interact`.
  - It sends to the entry at the player's position. With an id as the first word it uses that entry, and with no position match and exactly one entry it uses that one.
  - It works from anywhere: it activates the entry for one request if needed.
  - `/bx_chat` with no arguments lists the remote players per entry. This is presence, so it works with chat disabled too.
  - With chat disabled, sending a message is refused with "Chat bridge is disabled on this server (set blockexchange.live_chat = true in minetest.conf)".
  - Load it in the online block of `init.lua`.
- **`sync/ghosts.lua`**: entity `blockexchange:ghost`.
  - Entity properties:
    - `static_save = false`, `physical = false`, `pointable = false`;
    - `visual = "mesh"`, `mesh = "character.b3d"`, `textures = {"character.png^[opacity:140"}`, `use_texture_alpha = true`;
    - `glow = 6`, `nametag = name .. "@" .. server`, `nametag_color` light blue.
    - Without `player_api` it falls back to an upright `cube` scaled to `{x=0.6,y=1.8,z=0.6}`, using `util/placer_entity.lua` as reference.
  - Ghosts are keyed by `entry.id .. "/" .. server_name .. "/" .. name`.
  - `update` spawns missing ghosts and moves existing ones with `obj:move_to(pos1 + rel, true)` (interpolated) plus `set_yaw`. It removes ghosts absent from the response, and ghosts not updated for 20s.
  - Ghosts are only spawned when the target mapblock is loaded. All ghosts of an entry are cleared when it becomes inactive or is removed (`sync.remove`).
  - Walk animation when moving, using `set_animation` frames from `player_api` if present.
  - Add `player_api` to `optional_depends` in `mod.conf`.
- **HUD** (`hud.lua:18-44`): the region line shows `· N online elsewhere` when the entry has remote presence.
- **Settings** (`settingtypes.txt`):
  - `blockexchange.live` (bool, default true): presence and the bridge loop as a whole. When false, nothing in this plan runs.
  - `blockexchange.live_chat` (bool, default **false**): the chat bridge. It only has an effect when `blockexchange.live` is true.
  - `blockexchange.server_name` (string).
- **Docs:** mention `blockexchange.live_chat` in the mod README settings section, noting that chat goes through the blockexchange server and is logged with the account name there.

### Tests (mtt)
- `mtt/sync_live_spec.lua`:
  - Create a schematic and a sync entry. Call `blockexchange.api.live` directly with a second fake instance id to post a message and presence.
  - Run the bridge for a fakelib player inside the region and assert the chat line is delivered and a ghost entity exists at the right absolute position.
  - Post `left`, then assert the ghost is removed.
  - Assert local chat is queued and visible to the fake second instance. The mtt `minetest.conf` sets `blockexchange.live_chat = true` for this.
  - With `blockexchange.sync.live.chat_enabled` forced to false: local chat is not queued, a remote message is not delivered, the ghost still appears, and `/bx_chat <msg>` is refused.
- Register the spec at the end of `init.lua` with the other specs.

## Proposals for showing remote players (only #1 is built now)
1. **Ghost entity** (built): a translucent player model with a nametag that moves smoothly and turns. It is the most natural option, and it reads well up close and in screenshots.
2. **HUD waypoints**: a `hud_add{type="waypoint"}` per remote player for local players in the region, visible through walls with distance. Cheap, and helps find each other in large builds. It could be toggled by `/bx_chat` or the HUD.
3. **Particle trail / beacon**: a short-lived `add_particlespawner` at each remote position, such as a vertical light column above the head. Very light on resources, and visible from far away. No name and no facing.
4. **Edit highlights**: after an auto-pull applies remote changes, briefly spawn particles or a wireframe box on the changed nodes, so players can see where others are building. It plugs into `sync/pull.lua` `apply`.
5. **Remote cursor**: report each player's pointed node (a raycast from the eye). Draw a selection-box entity at that node on other servers, showing what the other person is about to dig or place.
6. **Edit Online (wasm) participation** (follow-up): browser editors could join the same endpoint, so chat and ghosts would include web users.

## Verification
- Server: `go test ./db/... ./api/...` with the test DB from `test-env.sh`, then `go vet ./...`.
- Mod: `luacheck .`, then `docker compose up -d --wait postgres bx && docker compose up --no-deps --exit-code-from mtt mtt`, built against the local server image with the new endpoint.
- Manual:
  - Run the server locally, start two Luanti worlds pointed at it with `blockexchange.live_chat = true`, and `/bx_sync` the same schematic in both.
  - Walk into the region in both worlds and chat. The message should show up on the other side with `[bx] <name@server>`.
  - Each side should see a ghost that follows the other player.
  - Set `blockexchange.live_chat = false` in one world and restart it. Its chat should no longer reach the other side or show remote chat there, while ghosts still work both ways.
  - Walking out should remove the ghost within a few seconds and stop requests (the server logs show no more `/live` calls).

# Skybox presets for the 3D view: admins curate them, owners pick one

## Context
Commit 38a3d96 added a per-schematic sky (`view_sky` jsonb) to the 3D view. The owner can choose regular, plain color, or skybox, and for a skybox they type 6 texture strings by hand (`SchemaSkyEditor.vue`). This is error-prone: users don't know the media file names, and the face order is confusing. In the new design:
- **Admins** create named **skybox presets** (name, description, fog color, 6 textures) on a new admin page.
- **Owners** (and admins, on any schematic) choose between *Regular*, *Plain color* (color picker, unchanged), and *Skybox*, where they pick from the preset list. Typing textures on a schematic is no longer possible.

Decisions (from the user):
- A schematic **references** the preset (`skybox_uid`). When an admin edits a preset, every schematic that uses it changes. Deleting a preset resets those schematics to the regular sky.
- **Existing custom skyboxes are converted to presets** by the migration.
## 1. Backend

### Migration `db/migrations/28_skybox.up.sql` (use the next free number)
```sql
-- skybox presets for the 3d view, managed by admins, picked by the schematic owners
create table skybox(
    uid uuid primary key not null default gen_random_uuid(),
    name varchar(128) not null unique,
    description varchar not null default '',
    -- "#rrggbb", fog color
    base_color varchar(7) not null default '#8cbafa',
    -- 6 texture strings in player:set_sky order: Y+, Y-, X+, X-, Z-, Z+
    textures jsonb not null,
    created bigint not null default 0
);
```
Then convert the existing custom skyboxes in the same migration:
- Insert one preset for each distinct `(view_sky->'textures', view_sky->>'base_color')`, using `distinct on`. Name it `'<schema name> (<username>)'`. This name is unique because every schematic belongs to exactly one group.
- `update schema set view_sky = jsonb_build_object('type','skybox','skybox_uid', k.uid::text) from skybox k where view_sky->>'type' = 'skybox' and view_sky->'textures' = k.textures and coalesce(view_sky->>'base_color','#8cbafa') = k.base_color`.

### Types
- New file `types/skybox.go` with `Skybox{UID, Name, Description, BaseColor, Textures []string (gorm serializer:json), Created}` and `TableName() "skybox"`.
- In `types/schema.go`, add `SkyboxUID string json:"skybox_uid,omitempty"` to `SchemaViewSky`.
  - **Stored** form: `{type:"plain", base_color}` or `{type:"skybox", skybox_uid}`.
  - **Returned** form: for a skybox, the search adds the preset's `base_color` and `textures`, plus `name`. The viewer's `SkyParameters` ignores the extra fields, so `SchemaViewer.vue` and luanti-viewer need no changes.

### Repository `db/skybox.go` (`SkyboxRepo` in `db/repositories.go`)
- `GetAll` (ordered by name), `GetByUID`, `GetByName`, `Create`, `Update`.
- `Delete(uid)`: in one transaction, run `update schema set view_sky = null where view_sky->>'skybox_uid' = ?`, then delete the row.
- Copy the pattern from `db/git_media_source.go` and `db/tag.go`.

### Resolve presets in the search (`db/schemasearch.go`)
- Next to `view_sky`, select `(select to_jsonb(k) from skybox k where k.uid::text = view_sky->>'skybox_uid')`.
- When the sky is a skybox, copy that preset's `base_color` and `textures` into `ViewSky`.
- If the preset is missing (a stale reference), set `ViewSky = nil`, which means the regular sky.

### API
- **Presets**: new file `api/skybox.go`, modeled on `api/tags.go`:
  - `GET /api/skybox` is public.
  - `POST /api/skybox`, `PUT /api/skybox/{uid}` and `DELETE /api/skybox/{uid}` require `JWTPermissionAdmin`.
  - `SkyboxRequest.validate()` checks: the name is trimmed, 1–128 characters, and unique (409 on conflict, like `checkTagNameAvailable`); the base color matches `#rrggbb`; there are exactly 6 textures. For each texture, move the existing checks out of `validateViewSky` (`api/schema_view_sky.go`) into a shared `validateSkyTexture`: not empty, at most 256 characters, no control characters.
- **Schematic sky** (`api/schema_view_sky.go`): `validateViewSky` now rejects `textures` for every type. For `skybox` it requires a `skybox_uid` that exists (400 if unknown) and ignores any `base_color`. The PUT returns the resolved sky, so the editor can preview and store it as is.

### Tests
- New file `api/skybox_test.go`:
  - CRUD as admin; 403 for a non-admin.
  - The validation table.
  - A duplicate name gives 409.
  - Deleting a preset resets a schematic that uses it to `nil`.
  - Editing a preset changes the textures returned by the search.
- Update `api/schema_view_sky_test.go`: a skybox is set with a preset uid; an unknown uid or a request with textures gives 400; the search returns the resolved textures.

## 2. Frontend

### API client and store
- `public/src/api/types.ts`:
  - New `Skybox` and `SkyboxRequest` types.
  - `SchemaViewSky` gets `skybox_uid?` and `name?`.
- New file `public/src/api/skybox.ts` (`get_skyboxes`, `create_skybox`, `update_skybox`, `delete_skybox`), following the shape of `api/tags.ts`.
- New file `public/src/service/skyboxes.ts`: a reactive cache with `fetch_skyboxes` and `get_skyboxes`, like `service/tags.ts`.
- New file `public/src/service/sky_textures.ts`: move `texture_files`, `collect_files` and the batched missing-media check here from `SchemaSkyEditor.vue`, so the admin page can use them too.

### Admin page `public/src/components/pages/Skyboxes.vue`, route `/skyboxes`
- Add a `SKYBOXES` breadcrumb, a route in `routes.ts`, and a NavBar entry in the admin section next to Tags (`NavBar.vue:127`).
- The layout follows `Tags.vue`: an add/edit form card above a list.
  - The form has name, description, a fog color picker, and the 6 face inputs. Move the `FACES` table, with its labels and placeholders, out of `SchemaSkyEditor.vue` into the service.
  - The page shows a missing-media warning, using `sky_textures.ts`.
  - It shows a small cross-shaped thumbnail of the 6 faces, using `/api/media/mediafile/{name}` for the first file of each texture. This is best effort: modifiers are not applied.
- The list shows the name, description, and thumbnail, with Edit and Delete buttons. Delete asks for confirmation and warns that schematics using the preset go back to the regular sky.
- Non-admins see the list read-only.

### Editor `public/src/components/schemaview/SchemaSkyEditor.vue`
- The Type select stays: Regular, Plain color, or Skybox.
  - **Plain**: the color picker, as now.
  - **Skybox**: a list of the presets (a list group showing name and description, with the thumbnail component from the admin page). There are no texture inputs or fog color. If no presets exist, the Skybox option is disabled and a hint says that admins add presets under *Skyboxes*.
- The form holds `skybox_uid`. The preview emits the resolved preset `{type:"skybox", skybox_uid, base_color, textures}` from the store.
- `dirty` compares the stored form (type plus color, or type plus uid) with the schematic's sky.
- After saving, the editor emits the resolved sky that the PUT returned.
- `SchemaView3d.vue` calls `fetch_skyboxes()` when the editor opens. Update the help text ("a plain color or a skybox preset").

## Verification
- `go test ./api/... ./db/...` against the test DB (`test-env.sh`), and `npm run build` / type check in `public/`.
- Migration on a copy of the dev DB that already has a custom skybox: a preset appears, the schematic references it, and the 3D view looks the same as before.
- Manual test with `docker-compose` dev:
  1. As admin, create a preset on `/skyboxes` and check the missing-media warning and the thumbnail.
  2. As the owner, open the 3D view, choose Sky → Skybox, pick the preset (it previews live), save, and reload.
  3. As admin, edit the preset's textures. The schematic's view changes.
  4. Delete the preset. The schematic shows the regular sky.
  5. As a non-admin, `POST /api/skybox` returns 403.

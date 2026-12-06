# 3D view tour: stored waypoints, playback with custom speed (+ GIF evaluation)

## Context
The 3D view (`public/src/components/pages/SchemaView3d.vue`) can save one start view (`view_camera`) and a sky (`view_sky`). There's no way to show a build as a camera flight. This feature lets the owner (or an admin) record a **tour**: a list of waypoints (camera position + look target). The tour is stored per schematic, and anyone who opens the 3D view can play it back. The tour has a base speed, each segment can override it, and the viewer picks a playback multiplier. GIF recording is only evaluated here (see the last section) and will be implemented later.

Decisions (from the user):
- The tour is stored **per schematic on the server**. Only the owner or an admin edits it, like the start view and sky.
- **Speed:** the tour has a base speed in nodes/s. Each waypoint can override the speed of the segment after it and can add a pause. At play time there is a multiplier from 0.25x to 4x.
- **GIF:** evaluate only.

The first step of the implementation commits this plan as `plans/view-tour.md`, the same way earlier plans were committed.

## 1. luanti-viewer 1.8.0 (`~/git/luanti-viewer`)
The viewer has no way to move the camera from outside. `Viewer` in `src/types.ts` and `src/view.ts` has no setter.
- Add `setCamera(camera: ViewerCamera): void` to `Viewer`.
  - It sets the position in engine coordinates, with x mirrored the way `options.camera` is applied in `view.ts:136-141`, then calls `camera.lookAt(target)`.
  - It resets the fall/jump velocity of the walking mode.
  - The touch `lookEuler` already takes its value from the quaternion when a drag starts, so it needs no change.
  - The next frame reports the new camera through `events.camera` as usual.
- Add a test in `src/view.test.ts`, if the existing test setup can construct a view. Otherwise test the conversion helper.
- Bump the version, tag and publish. Then bump `public/package.json` here to `^1.8.0`, as was done for the sky in 1.7.0.

## 2. Backend
Use the same pattern as `view_sky`: `api/schema_view_sky.go`, `db/schema.go:76` `UpdateViewSky`, and the `db/schemasearch.go` column list and scan.
- **Migration** `db/migrations/28_schema_view_tour.up.sql`: `alter table schema add column view_tour jsonb;` Use the next free number at implementation time.
- **Types** in `types/schema.go`:
  ```go
  type SchemaViewTour struct {
      Speed     float64              `json:"speed"`     // base speed in nodes/s
      Waypoints []SchemaViewWaypoint `json:"waypoints"`
  }
  type SchemaViewWaypoint struct {
      Position Vector3  `json:"position"`
      Target   Vector3  `json:"target"`
      Speed    *float64 `json:"speed,omitempty"` // speed of the segment to the next waypoint, nil: tour speed
      Pause    float64  `json:"pause,omitempty"` // seconds to wait at this waypoint
  }
  ```
  Add the field `ViewTour *SchemaViewTour` with `json:"view_tour" gorm:"column:view_tour;serializer:json"` on `Schema`.
- **Repository:** `SchemaRepository.UpdateViewTour(uid, tour)`. Add `view_tour` to the select and scan in `db/schemasearch.go`, unmarshalled like `view_sky` at lines 241-245.
- **API** in a new file `api/schema_view_tour.go`, registered in `api/routes.go` next to `view_sky`:
  - `PUT /api/schema/{schema_uid}/view_tour` and `DELETE /api/schema/{schema_uid}/view_tour`, using `CheckPermission(JWTPermissionManagement)` and `loadOwnedSchema`, as in `SetSchemaViewSky`.
  - `validateViewTour` checks:
    - 2 to 100 waypoints;
    - speed is finite and between 0.5 and 200;
    - a waypoint speed, if set, has the same range;
    - pause is between 0 and 60;
    - every position and target passes `schema.CheckPosition(...)` (`types/schema.go`, the same check `view_camera` uses);
    - position != target.
- **Tests:** `api/schema_view_tour_test.go`, modeled on `api/schema_view_sky_test.go`. Cover the validation table, owner vs. other user vs. admin, set then search returns the tour, and delete.

## 3. Frontend
- **API client:** in `public/src/api/types.ts`, add the `SchemaViewTour` and `SchemaViewWaypoint` interfaces and `view_tour: SchemaViewTour | null` on `Schema`. In `public/src/api/schema.ts`, add `schema_set_view_tour` and `schema_reset_view_tour`, copying `schema_set_view_sky`.
- **Path math:** a new file `public/src/service/view_tour.ts`, framework-free so it can be tested. It uses `three` (already a dependency):
  - `build_tour_path(tour)` returns `{ duration, sample(t): ViewerCamera }`.
  - **Position:** a centripetal `CatmullRomCurve3` through the waypoint positions. Waypoint i sits at curve parameter i/(n-1).
  - **Arc length:** for each segment, sample the curve (about 32 steps) into a cumulative arc-length table. This makes the speed within a segment constant.
  - **Duration of a segment:** length / (segment speed or tour speed), plus the pause at its start waypoint. A segment that only turns the camera (length < 0.5 nodes) gets its duration from the turn angle, at 60°/s. This avoids a zero duration.
  - **Look direction:** convert each waypoint's (target - position) to a quaternion and slerp between the waypoints with a smoothstep. Then target = position + direction × 10. Interpolating the target points directly would make the view swing around.
  - Ease in and out at the start and end of the whole tour, so it doesn't start or stop abruptly.
  - Positions are engine coordinates. Mirroring is the viewer's job, so `setCamera` takes `ViewerCamera` as it is.
- **`SchemaViewer.vue`:** expose `set_camera(camera)`, which wraps `viewer.setCamera`, and `set_collision(enabled)`.
- **New `public/src/components/schemaview/SchemaTourPlayer.vue`** (playback, shown to everyone when `view_tour` is set):
  - Controls: Play/Pause, Stop, a playback-speed select (0.25 / 0.5 / 1 / 2 / 4x), a progress bar and the elapsed / total time.
  - It drives a `requestAnimationFrame` loop that calls `sample(t)` and then `set_camera`.
  - At start it calls `set_collision(false)`, so gravity doesn't fight the playback.
  - **User takeover:** the page already receives camera events. If a reported camera differs from the last camera that was set by more than a small epsilon, the user moved, so playback pauses.
  - The loop stops on unmount.
- **New `public/src/components/schemaview/SchemaTourEditor.vue`** (owner/admin only, toggled by a "Tour" button like `SchemaSkyEditor`):
  - A list of waypoints. Each row shows its index, the rounded position, a speed override field (empty means the tour speed), a pause field, and Go to (calls `set_camera`), Move up/down, Replace with current view, and Delete.
  - "Add current view" appends `rounded_camera()`. Move that helper from `SchemaView3d.vue` into the viewer service so it can be shared.
  - A base speed field.
  - "Preview" plays the unsaved tour through the same player component.
  - Save, plus Delete tour with a confirm. Error and success alerts work as in the sky editor.
- **`SchemaView3d.vue`:**
  - Add the Tour button (owner/admin) and put the player below the viewer when a tour exists or is being edited.
  - Forward camera events from `SchemaViewer` (add an emit `camera`), so the player can detect a takeover.
  - Update the help text.
  - Optional: `?tour=1` in the URL autoplays the tour, which makes tours easy to share.

## 4. GIF recording: evaluation (not implemented now)
| Option | How | Pro | Con |
|---|---|---|---|
| **A. Real-time canvas grab** | During playback, copy the WebGL canvas into a small 2D canvas every 1/fps, `getImageData`, and encode with `gifenc` in a worker | No viewer changes | Uneven or dropped frames on slow devices. Mapblocks pop in while loading (`VIEW_RANGE` streaming). Timing depends on the device fps. |
| **B. Offline, frame-exact rendering** (recommended) | New viewer API: `whenLoaded(): Promise<void>` (no pending mapblocks or meshes around the camera) and `renderFrame({ width, height, time }): ImageData` (render, then read the pixels synchronously; `takeScreenshot` in `src/scene.ts` already resizes, renders and restores). Loop `t += 1/fps`: `setCamera(sample(t))`, await `whenLoaded`, capture, then quantize and encode in a worker with `gifenc` (about 9 KB, MIT). | Smooth, complete frames at a fixed fps, independent of the device. The animated textures' `time` is controlled. The frame pipeline can be reused for video. | Viewer changes are needed. Large tours render slower than real time, so the UI needs a progress bar and Cancel. |
| **C. MediaRecorder WebM** | `canvas.captureStream()` with `MediaRecorder` | Native, small files, full color | Not a GIF, and some forums or chats won't embed it. It runs in real time with the same problems as A, and its timestamps come from the wall clock, so it can't be combined with offline rendering. |
| **D. WebCodecs MP4** | B's frames, then `VideoEncoder` and an MP4 muxer | Frame-exact, small, full color | Not a GIF. Needs a muxer dependency, and browser support is uneven (Safari is late). |
| **E. Server-side** | Headless render plus ffmpeg | — | A GPU or headless WebGL on the server is heavy, and it duplicates the client viewer. Rejected. |

GIF limits to plan for:
- 256 colors per frame: use `gifenc` `quantize` (rgb565) with a palette per frame. Sky gradients band slightly, which is acceptable for voxel art.
- File size: 480×270 at 15 fps for 10 s is 150 frames, roughly 5–15 MB.
- Proposed caps: width ≤ 640, fps between 10 and 20, duration ≤ 30 s.
- Encode frame by frame, streaming, so memory stays flat.

**Recommendation:** use B with `gifenc` when this is built. Add D (MP4) later on the same frame pipeline, for users who want quality over embeddability. The `setCamera` API and the `build_tour_path().sample(t)` design in this plan are what B needs, so nothing has to be reworked.

## Verification
- `go test ./api/... ./db/...`: the new tour tests, plus the existing sky and camera tests still pass. The migration applies in the test env (`test-env.sh`).
- luanti-viewer: `npm test`, plus a manual check in its dev page that `setCamera` moves and turns the camera, and that walking mode doesn't fall right after the call.
- `cd public && npm run type-check && npm run lint && npm run build`.
- Manual, with `docker-compose up` and the dev server, signed in as the owner:
  - Open a schematic's 3D view, add 4 waypoints and set a speed override and a pause.
  - Preview, then Save, then reload: the tour persists.
  - As a logged-out visitor, Play at 0.5x and 2x: the duration scales, movement is smooth, the camera doesn't jump at the waypoints, and the pause holds.
  - Moving the mouse or pressing WASD during playback pauses it.
  - Test a large schematic (above `VIEW_RANGE_THRESHOLD`): mapblocks stream in along the path.
  - As a non-owner, PUT is rejected with 403.

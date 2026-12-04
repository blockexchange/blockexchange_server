import { fetch_json, fetch_json_checked } from "./util";
import type { ErrorResponse, Schema, SchemaScreenshot, SchemaSearchRequest, SchemaSearchResponse, SchemaUpdateError, SchemaViewCamera, SchemaViewSky } from "./types";

export const schema_search = (search: SchemaSearchRequest) => fetch_json<SchemaSearchResponse[]>(`/api/search/schema`, {
	method: "POST",
	body: JSON.stringify(search)
});

export const schema_count = (search: SchemaSearchRequest) => fetch_json<number>(`/api/count/schema`, {
	method: "POST",
	body: JSON.stringify(search)
});

export const schema_update = (schema: Schema) => fetch_json_checked<Schema, SchemaUpdateError>(`/api/schema/${schema.uid}`, {
	method: "PUT",
	body: JSON.stringify(schema)
});

export const schema_set_tags = (schema_uid: string, tags: string[]) => fetch_json<boolean>(`/api/schema/${schema_uid}/tags`, {
	method: "POST",
	body: JSON.stringify(tags)
});

// previews in display order, the first one is the default
export const get_schema_screenshots = (schema_uid: string) => fetch_json<SchemaScreenshot[]>(`/api/schema/${schema_uid}/screenshots`);

export const schema_screenshot_url = (s: SchemaScreenshot) => `/api/schema/${s.schema_uid}/screenshots/${s.uid}`;

export const schema_update_screenshot = (schema_uid: string) => fetch_json<unknown>(`/api/schema/${schema_uid}/screenshot/update`, {
	method: "POST"
});

export const schema_update_info = (schema_uid: string) => fetch_json<Schema>(`/api/schema/${schema_uid}/update`, {
	method: "POST"
});

export const schema_delete = (schema_uid: string) => fetch_json<boolean>(`/api/schema/${schema_uid}`, {
	method: "DELETE",
});

export const schema_update_mods = (schema_uid: string) => fetch_json<string[]>(`/api/schema/${schema_uid}/mods/update`, {
	method: "POST"
});

export const schema_set_view_camera = (schema_uid: string, camera: SchemaViewCamera) => fetch_json_checked<SchemaViewCamera, ErrorResponse>(`/api/schema/${schema_uid}/view_camera`, {
	method: "PUT",
	body: JSON.stringify(camera)
});

export const schema_reset_view_camera = (schema_uid: string) => fetch_json_checked<boolean, ErrorResponse>(`/api/schema/${schema_uid}/view_camera`, {
	method: "DELETE"
});

// returns the stored sky, null for the regular sky
export const schema_set_view_sky = (schema_uid: string, sky: SchemaViewSky) => fetch_json_checked<SchemaViewSky | null, ErrorResponse>(`/api/schema/${schema_uid}/view_sky`, {
	method: "PUT",
	body: JSON.stringify(sky)
});

export const schema_reset_view_sky = (schema_uid: string) => fetch_json_checked<boolean, ErrorResponse>(`/api/schema/${schema_uid}/view_sky`, {
	method: "DELETE"
});

// discards the saved player state (position, inventory) of the "Edit Online" client, the next start is a fresh one
export const schema_delete_wasm_state = (schema_uid: string) => fetch_json_checked<boolean, ErrorResponse>(`/api/schema/${schema_uid}/wasm/state`, {
	method: "DELETE"
});

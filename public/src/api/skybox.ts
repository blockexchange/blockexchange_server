import { fetch_json, fetch_json_checked } from "./util";
import type { Skybox, SkyboxRequest } from "./types";

export const get_skyboxes = () => fetch_json<Skybox[]>(`/api/skybox`);

export const create_skybox = (req: SkyboxRequest) => fetch_json_checked<Skybox>(`/api/skybox`, {
	method: "POST",
	body: JSON.stringify(req)
});

export const update_skybox = (uid: string, req: SkyboxRequest) => fetch_json_checked<Skybox>(`/api/skybox/${encodeURIComponent(uid)}`, {
	method: "PUT",
	body: JSON.stringify(req)
});

export const delete_skybox = (uid: string) => fetch_json_checked<boolean>(`/api/skybox/${encodeURIComponent(uid)}`, {
	method: "DELETE"
});

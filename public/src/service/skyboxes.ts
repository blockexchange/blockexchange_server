import { reactive } from 'vue';
import { get_skyboxes as api_get_skyboxes } from "../api/skybox";
import type { Skybox } from "../api/types";

// skybox presets, ordered by name
const store = reactive<{ list: Skybox[] }>({
	list: []
});

export const fetch_skyboxes = async () => {
	store.list = await api_get_skyboxes();
};
export const get_skyboxes = () => store.list;

<script setup lang="ts">
import { computed, onUnmounted, reactive, ref, watch } from 'vue';

import { schema_reset_view_sky, schema_set_view_sky } from "../../api/schema";
import type { ErrorResponse, Schema, SchemaViewSky, SchemaViewSkyType } from "../../api/types";
import { get_skyboxes } from "../../service/skyboxes";
import { DEFAULT_SKY_COLOR } from "../../service/sky_textures";
import debounce from "../../util/debounce";
import SkyboxThumbnail from "../skybox/SkyboxThumbnail.vue";

// edits the sky of the 3d viewer, every change is shown in the viewer right away (preview)
// and only stored with "Save"
const props = defineProps<{
	schema: Schema;
}>();

// preview: sky to show in the viewer, null for the regular sky
// saved: the stored (resolved) sky after a save, null for the regular sky
const emit = defineEmits<{
	preview: [sky: SchemaViewSky | null];
	saved: [sky: SchemaViewSky | null];
}>();

const skyboxes = computed(get_skyboxes);

const TYPES: { value: SchemaViewSkyType; label: string }[] = [
	{ value: "regular", label: "Regular (follows the time of day)" },
	{ value: "plain", label: "Plain color" },
	{ value: "skybox", label: "Skybox" }
];

interface Form {
	type: SchemaViewSkyType;
	base_color: string;
	skybox_uid: string;
}

const to_form = (sky: SchemaViewSky | null): Form => ({
	type: sky?.type ?? "regular",
	base_color: sky?.type == "plain" ? sky.base_color ?? DEFAULT_SKY_COLOR : DEFAULT_SKY_COLOR,
	skybox_uid: sky?.skybox_uid ?? ""
});

// the stored form of a sky (type plus color or type plus preset), null for the regular sky
const to_stored = (f: Form): SchemaViewSky | null => {
	switch (f.type) {
	case "regular": return null;
	case "plain": return { type: "plain", base_color: f.base_color };
	case "skybox": return { type: "skybox", skybox_uid: f.skybox_uid };
	}
};

const form = reactive<Form>(to_form(props.schema.view_sky));

const selected_skybox = computed(() => skyboxes.value.find(k => k.uid == form.skybox_uid));

// the sky to show in the viewer, a skybox is resolved from the preset list (null until a preset is picked)
const preview = computed((): SchemaViewSky | null => {
	if (form.type != "skybox") {
		return to_stored(form);
	}
	const k = selected_skybox.value;
	return k ? { type: "skybox", skybox_uid: k.uid, base_color: k.base_color, textures: k.textures, name: k.name } : null;
});

const stored = computed(() => to_stored(form));
const dirty = computed(() => JSON.stringify(stored.value) != JSON.stringify(to_stored(to_form(props.schema.view_sky))));
const incomplete = computed(() => form.type == "skybox" && !selected_skybox.value);

// preview of the changes, the viewer keeps the previous sky until the skybox textures are loaded
const preview_debounced = debounce((s: SchemaViewSky | null) => emit("preview", s), 300);
watch(preview, s => preview_debounced(s));

// back to the stored sky once the editor is closed
onUnmounted(() => emit("preview", props.schema.view_sky ?? null));

const busy = ref(false);
const saved = ref(false);
const error = ref("");

// any change hides the last result
watch(stored, () => saved.value = false);

const save = async () => {
	if (busy.value || incomplete.value) {
		return;
	}
	busy.value = true;
	saved.value = false;
	error.value = "";
	try {
		let result: SchemaViewSky | null = null;
		if (stored.value) {
			result = await schema_set_view_sky(props.schema.uid, stored.value);
		} else {
			await schema_reset_view_sky(props.schema.uid);
		}
		emit("saved", result);
		saved.value = true;
	} catch (e) {
		error.value = (e as ErrorResponse).message ?? String(e);
	} finally {
		busy.value = false;
	}
};

const revert = () => {
	Object.assign(form, to_form(props.schema.view_sky));
	error.value = "";
};
</script>

<template>
	<div class="card">
		<div class="card-header">Sky</div>
		<div class="card-body">
			<div class="row g-3">
				<div class="col-md-6">
					<label class="form-label" for="sky-type">Type</label>
					<select id="sky-type" class="form-select" v-model="form.type">
						<option v-for="t in TYPES" :key="t.value" :value="t.value"
							:disabled="t.value == 'skybox' && skyboxes.length == 0 && form.type != 'skybox'">
							{{ t.label }}
						</option>
					</select>
					<div class="form-text" v-if="skyboxes.length == 0">
						No skyboxes available yet, admins add them under <router-link to="/skyboxes">Skyboxes</router-link>.
					</div>
				</div>
				<div class="col-md-6" v-if="form.type == 'plain'">
					<label class="form-label" for="sky-color">Sky color</label>
					<div class="d-flex gap-2 align-items-center">
						<input id="sky-color" type="color" class="form-control form-control-color" v-model="form.base_color">
						<code>{{ form.base_color }}</code>
					</div>
				</div>
			</div>
			<div class="list-group mt-3" v-if="form.type == 'skybox'" role="radiogroup" aria-label="Skybox">
				<button v-for="k in skyboxes" :key="k.uid" type="button" role="radio" :aria-checked="form.skybox_uid == k.uid"
					class="list-group-item list-group-item-action d-flex align-items-center gap-3"
					:class="{ active: form.skybox_uid == k.uid }" @click="form.skybox_uid = k.uid">
					<skybox-thumbnail :textures="k.textures"/>
					<span>
						<span class="d-block fw-semibold">{{ k.name }}</span>
						<span class="d-block small" v-if="k.description">{{ k.description }}</span>
					</span>
				</button>
				<div class="list-group-item text-muted-bx" v-if="skyboxes.length == 0">
					No skyboxes available.
				</div>
			</div>
			<div class="alert alert-danger mt-3 mb-0" v-if="error">Saving the sky failed: {{ error }}</div>
			<div class="alert alert-success mt-3 mb-0" v-if="saved">Sky saved, everyone sees it in the 3D view.</div>
			<div class="d-flex flex-wrap gap-2 mt-3">
				<button type="button" class="btn btn-success" :disabled="busy || !dirty || incomplete" @click="save"
					:title="incomplete ? 'Pick a skybox' : 'Save the sky for everyone'">
					<i class="fa" :class="busy ? 'fa-spinner fa-spin' : 'fa-floppy-disk'"></i>
					Save
				</button>
				<button type="button" class="btn btn-outline-secondary" :disabled="busy || !dirty" @click="revert"
					title="Discard the changes and show the saved sky again">
					<i class="fa fa-rotate-left"></i>
					Revert
				</button>
			</div>
		</div>
	</div>
</template>

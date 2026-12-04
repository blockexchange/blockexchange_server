<script setup lang="ts">
import { computed, onUnmounted, reactive, ref, watch } from 'vue';
import { parseTexture, type TexturePart } from "@buckaroobanzay/luanti-viewer";

import { schema_reset_view_sky, schema_set_view_sky } from "../../api/schema";
import { get_mediafile_infos_batch } from "../../api/media";
import type { ErrorResponse, Schema, SchemaViewSky, SchemaViewSkyType } from "../../api/types";
import debounce from "../../util/debounce";

// edits the sky of the 3d viewer, every change is shown in the viewer right away (preview)
// and only stored with "Save"
const props = defineProps<{
	schema: Schema;
}>();

// preview: sky to show in the viewer, null for the regular sky
// saved: the stored sky after a save, null for the regular sky
const emit = defineEmits<{
	preview: [sky: SchemaViewSky | null];
	saved: [sky: SchemaViewSky | null];
}>();

// the default sky color of the viewer, a better start than the white of the engine
const DEFAULT_COLOR = "#8cbafa";

// engine order of the skybox textures
const FACES = [
	{ label: "Top", axis: "Y+", placeholder: "sky_top.png" },
	{ label: "Bottom", axis: "Y−", placeholder: "sky_bottom.png" },
	{ label: "East", axis: "X+", placeholder: "sky_east.png" },
	{ label: "West", axis: "X−", placeholder: "sky_west.png" },
	{ label: "South", axis: "Z−", placeholder: "sky_south.png" },
	{ label: "North", axis: "Z+", placeholder: "sky_north.png" }
];

const TYPES: { value: SchemaViewSkyType; label: string }[] = [
	{ value: "regular", label: "Regular (follows the time of day)" },
	{ value: "plain", label: "Plain color" },
	{ value: "skybox", label: "Skybox (6 textures)" }
];

interface Form {
	type: SchemaViewSkyType;
	base_color: string;
	textures: string[];
}

const to_form = (sky: SchemaViewSky | null): Form => ({
	type: sky?.type ?? "regular",
	base_color: sky?.base_color ?? DEFAULT_COLOR,
	textures: FACES.map((_, i) => sky?.textures?.[i] ?? "")
});

const form = reactive<Form>(to_form(props.schema.view_sky));

// the form as sky parameters, null for the regular sky
const to_sky = (f: Form): SchemaViewSky | null => {
	switch (f.type) {
	case "regular": return null;
	case "plain": return { type: "plain", base_color: f.base_color };
	case "skybox": return { type: "skybox", base_color: f.base_color, textures: f.textures.map(t => t.trim()) };
	}
};

const sky = computed(() => to_sky(form));
const dirty = computed(() => JSON.stringify(sky.value) != JSON.stringify(props.schema.view_sky ?? null));
const incomplete = computed(() => form.type == "skybox" && form.textures.some(t => t.trim() == ""));

// preview of the changes, the viewer keeps the previous sky until the skybox textures are loaded
const preview_debounced = debounce((s: SchemaViewSky | null) => emit("preview", s), 300);
watch(sky, s => preview_debounced(s));

// back to the stored sky once the editor is closed
onUnmounted(() => emit("preview", props.schema.view_sky ?? null));

// collects the image file names of a texture string, including the ones in modifiers like "[combine"
const MEDIA_FILE = /[\w.-]+\.(png|jpe?g|tga)/gi;
const collect_files = (parts: TexturePart[], out: Set<string>) => {
	for (const part of parts) {
		if (part.type == "file") {
			out.add(part.name);
		} else if (part.type == "group") {
			collect_files(part.parts, out);
		} else {
			part.args.match(MEDIA_FILE)?.forEach(name => out.add(name));
		}
	}
};

const texture_files = (texture: string) => {
	const files = new Set<string>();
	try {
		collect_files(parseTexture(texture), files);
	} catch (e) {
		console.warn(`unparseable texture '${texture}'`, e);
		texture.match(MEDIA_FILE)?.forEach(name => files.add(name));
	}
	return files;
};

// referenced media files that don't exist on the server (a warning, saving is still possible)
const missing_files = ref<string[]>([]);
let check_id = 0;

const check_media = debounce(async (textures: string[]) => {
	const id = ++check_id;
	const names = new Set<string>();
	textures.forEach(t => texture_files(t).forEach(name => names.add(name)));
	if (names.size == 0) {
		missing_files.value = [];
		return;
	}
	try {
		const known = new Set((await get_mediafile_infos_batch(Array.from(names))).map(info => info.name));
		if (id == check_id) {
			missing_files.value = Array.from(names).filter(name => !known.has(name)).sort();
		}
	} catch (e) {
		console.warn("checking the skybox textures failed", e);
	}
}, 500);

watch(() => form.type == "skybox" ? [...form.textures] : [], textures => check_media(textures), { immediate: true });

const busy = ref(false);
const saved = ref(false);
const error = ref("");

// any change hides the last result
watch(sky, () => saved.value = false);

const save = async () => {
	if (busy.value || incomplete.value) {
		return;
	}
	busy.value = true;
	saved.value = false;
	error.value = "";
	try {
		let stored: SchemaViewSky | null = null;
		if (sky.value) {
			stored = await schema_set_view_sky(props.schema.uid, sky.value);
		} else {
			await schema_reset_view_sky(props.schema.uid);
		}
		emit("saved", stored);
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
						<option v-for="t in TYPES" :key="t.value" :value="t.value">{{ t.label }}</option>
					</select>
				</div>
				<div class="col-md-6" v-if="form.type != 'regular'">
					<label class="form-label" for="sky-color">
						{{ form.type == "skybox" ? "Fog color" : "Sky color" }}
					</label>
					<div class="d-flex gap-2 align-items-center">
						<input id="sky-color" type="color" class="form-control form-control-color" v-model="form.base_color">
						<code>{{ form.base_color }}</code>
					</div>
				</div>
			</div>
			<template v-if="form.type == 'skybox'">
				<div class="row g-3 mt-0">
					<div class="col-md-6 col-xl-4" v-for="(face, i) in FACES" :key="face.axis">
						<label class="form-label" :for="'sky-texture-' + i">{{ face.label }} ({{ face.axis }})</label>
						<input :id="'sky-texture-' + i" type="text" class="form-control font-monospace"
							maxlength="256" :placeholder="face.placeholder" v-model="form.textures[i]">
					</div>
				</div>
				<p class="small text-muted-bx mt-2 mb-0">
					Texture strings as in <code>player:set_sky</code>, modifiers like <code>^[colorize:#ff0000:50</code> are allowed.
					The top and bottom textures are oriented in line with the east face.
					The textures come from the media files of the server and are not darkened at night.
				</p>
				<div class="alert alert-warning mt-2 mb-0" v-if="missing_files.length > 0">
					These media files don't exist on the server and are shown as placeholders:
					<code v-for="name in missing_files" :key="name" class="me-2">{{ name }}</code>
				</div>
			</template>
			<div class="alert alert-danger mt-3 mb-0" v-if="error">Saving the sky failed: {{ error }}</div>
			<div class="alert alert-success mt-3 mb-0" v-if="saved">Sky saved, everyone sees it in the 3D view.</div>
			<div class="d-flex flex-wrap gap-2 mt-3">
				<button type="button" class="btn btn-success" :disabled="busy || !dirty || incomplete" @click="save"
					:title="incomplete ? 'A skybox needs all 6 textures' : 'Save the sky for everyone'">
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

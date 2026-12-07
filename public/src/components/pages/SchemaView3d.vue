<script setup lang="ts">
import { computed, ref, useTemplateRef, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';

import BreadCrumb from "../Breadcrumb.vue";
import LoadingBlock from "../LoadingBlock.vue";
import EmptyState from "../EmptyState.vue";
import SchemaViewer from "../schemaview/SchemaViewer.vue";
import SchemaMediaLicenses from "../schemaview/SchemaMediaLicenses.vue";
import SchemaMissingMedia from "../schemaview/SchemaMissingMedia.vue";
import SchemaSkyEditor from "../schemaview/SchemaSkyEditor.vue";
import { START, USERS, USER_DETAIL, SCHEMA_DETAIL, SCHEMA_VIEW_3D } from "../../util/breadcrumbs";

import { schema_search, schema_set_view_camera, schema_reset_view_camera } from "../../api/schema";
import { has_permission, get_user_uid } from "../../service/login";
import { fetch_skyboxes } from "../../service/skyboxes";
import type { ErrorResponse, Schema, SchemaViewCamera, SchemaViewSky } from "../../api/types";

const props = defineProps<{
	username: string;
	name: string;
}>();

const breadcrumb = computed(() => [
	START, USERS, USER_DETAIL(props.username),
	SCHEMA_DETAIL(props.username, props.name),
	SCHEMA_VIEW_3D(props.username, props.name)
]);

const detail_link = computed(() => `/schema/${props.username}/${props.name}`);

type SchemaViewerInstance = InstanceType<typeof SchemaViewer>;
type ExportLabel = "glTF" | "PNG";

const viewer = useTemplateRef<SchemaViewerInstance>("viewer");
// the running export, if any
const exporting = ref<ExportLabel | null>(null);

// media file names the viewer requested so far (adding a known name doesn't trigger an update)
const used_media = ref(new Set<string>());
const add_media = (filename: string) => used_media.value.add(filename);
// node names without a definition and media files that don't exist
const unknown_nodes = ref(new Set<string>());
const missing_media = ref(new Set<string>());
const add_unknown_node = (name: string) => unknown_nodes.value.add(name);
const add_missing_media = (filename: string) => missing_media.value.add(filename);

const export_error = ref<{ label: ExportLabel; message: string } | null>(null);

// runs an export of the viewer and downloads its result, only one export at a time
const run_export = async (label: ExportLabel, filename: string, fn: (v: SchemaViewerInstance) => Promise<Blob>) => {
	if (!viewer.value || exporting.value) {
		return;
	}
	exporting.value = label;
	export_error.value = null;
	try {
		const blob = await fn(viewer.value);
		const url = URL.createObjectURL(blob);
		const link = document.createElement("a");
		link.href = url;
		link.download = filename;
		link.click();
		setTimeout(() => URL.revokeObjectURL(url), 0);
	} catch (e) {
		console.error(`${label} export failed`, e);
		export_error.value = { label, message: e instanceof Error ? e.message : String(e) };
	} finally {
		exporting.value = null;
	}
};

const export_gltf = () => run_export("glTF", `${props.name}.glb`, v => v.export_gltf());
const export_png = () => run_export("PNG", `${props.name}.png`, v => v.export_png());

// the owner (or an admin) can save the current view as start view of the 3d viewer
const allow_edit = (schema: Schema) => (get_user_uid() == schema.user_uid || has_permission("ADMIN"));

const view_busy = ref(false);
const view_saved = ref(false);
const view_error = ref("");

// 2 decimals are plenty for node coordinates
const round = (v: number) => Math.round(v * 100) / 100;

// current camera of the viewer with rounded coordinates, null if not ready
const rounded_camera = (): SchemaViewCamera | null => {
	const camera = viewer.value?.get_camera();
	if (!camera) {
		return null;
	}
	return {
		position: { x: round(camera.position.x), y: round(camera.position.y), z: round(camera.position.z) },
		target: { x: round(camera.target.x), y: round(camera.target.y), z: round(camera.target.z) }
	};
};

// start camera from the url (?pos=x,y,z&target=x,y,z), null if missing or invalid
const route = useRoute();
const router = useRouter();

const parse_vec = (v: unknown) => {
	if (typeof v != "string") {
		return null;
	}
	const parts = v.split(",").map(Number);
	if (parts.length != 3 || !parts.every(Number.isFinite)) {
		return null;
	}
	return { x: parts[0]!, y: parts[1]!, z: parts[2]! };
};

const url_camera = ((): SchemaViewCamera | null => {
	const position = parse_vec(route.query.pos);
	const target = parse_vec(route.query.target);
	return position && target ? { position, target } : null;
})();

const link_copied = ref(false);
let link_copied_timer: ReturnType<typeof setTimeout> | undefined;

// puts the current camera into the url (to bookmark it) and copies the url to the clipboard
const copy_link = async () => {
	const camera = rounded_camera();
	if (!camera) {
		return;
	}
	const vec = (v: { x: number; y: number; z: number }) => `${v.x},${v.y},${v.z}`;
	await router.replace({ query: { ...route.query, pos: vec(camera.position), target: vec(camera.target) } });
	try {
		await navigator.clipboard.writeText(window.location.href);
		link_copied.value = true;
		clearTimeout(link_copied_timer);
		link_copied_timer = setTimeout(() => link_copied.value = false, 2000);
	} catch (e) {
		// the link is still in the address bar
		console.error("copying the link failed", e);
	}
};

const run_view_update = async (fn: () => Promise<void>) => {
	if (view_busy.value) {
		return;
	}
	view_busy.value = true;
	view_saved.value = false;
	view_error.value = "";
	try {
		await fn();
		view_saved.value = true;
	} catch (e) {
		view_error.value = (e as ErrorResponse).message ?? String(e);
	} finally {
		view_busy.value = false;
	}
};

const set_start_view = (schema: Schema) => run_view_update(async () => {
	const rounded = rounded_camera();
	if (!rounded) {
		throw new Error("viewer not ready");
	}
	schema.view_camera = await schema_set_view_camera(schema.uid, rounded);
});

const reset_start_view = (schema: Schema) => run_view_update(async () => {
	await schema_reset_view_camera(schema.uid);
	schema.view_camera = null;
});

// sky editor (owner / admin), its changes are previewed in the viewer
const sky_editor_open = ref(false);
// the skybox presets to pick from, fresh every time the editor opens
watch(sky_editor_open, open => {
	if (open) {
		fetch_skyboxes().catch(e => console.warn("loading the skyboxes failed", e));
	}
});
const preview_sky = (sky: SchemaViewSky | null) => viewer.value?.set_sky(sky);
const sky_saved = (schema: Schema, sky: SchemaViewSky | null) => schema.view_sky = sky;

const fetch_search_result = async () => {
	const r = await schema_search({
		schema_name: props.name,
		user_name: props.username
	});
	return r[0] ?? null;
};

const fetch_data = () => ({
	search_result: fetch_search_result()
});
</script>

<template>
	<bread-crumb :items="breadcrumb"/>
	<loading-block :fetch_data="fetch_data" v-slot="{ data }">
		<empty-state icon="circle-question" title="Schematic not found" v-if="!data.search_result">
			<p><b>{{ name }}</b> by {{ username }} doesn't exist or was renamed.</p>
			<router-link :to="'/user/' + username">See schematics by {{ username }}</router-link>
		</empty-state>
		<template v-else>
			<div class="d-flex flex-wrap justify-content-between align-items-start gap-3 mb-4">
				<div class="flex-grow-1" style="min-width: 0;">
					<h1 class="h2 mb-1 text-break">{{ data.search_result.schema.name }}</h1>
					<div class="text-muted-bx">
						by <router-link :to="'/user/' + username">{{ username }}</router-link> · 3D view
					</div>
				</div>
				<div class="d-flex flex-wrap gap-2">
					<template v-if="allow_edit(data.search_result.schema)">
						<button type="button" class="btn btn-outline-success" :disabled="view_busy"
							@click="set_start_view(data.search_result.schema)"
							title="Save the current camera position and view direction as the start view of this schematic">
							<i class="fa" :class="view_busy ? 'fa-spinner fa-spin' : 'fa-video'"></i>
							Set start view
						</button>
						<button type="button" class="btn btn-outline-secondary" :disabled="view_busy"
							v-if="data.search_result.schema.view_camera"
							@click="reset_start_view(data.search_result.schema)"
							title="Remove the saved start view, the viewer starts with an overview again">
							<i class="fa fa-rotate-left"></i>
							Reset start view
						</button>
						<button type="button" class="btn btn-outline-success" :class="{ active: sky_editor_open }"
							:aria-pressed="sky_editor_open" @click="sky_editor_open = !sky_editor_open"
							title="Change the sky of the 3D view: a plain color or a skybox preset">
							<i class="fa fa-cloud-sun"></i>
							Sky
						</button>
					</template>
					<button type="button" class="btn btn-outline-primary" @click="copy_link"
						title="Copy a link to the current position and view direction">
						<i class="fa" :class="link_copied ? 'fa-check' : 'fa-link'"></i>
						{{ link_copied ? "Copied" : "Copy link" }}
					</button>
					<button type="button" class="btn btn-outline-primary" :disabled="!!exporting" @click="export_png"
						title="Download the current view as PNG image">
						<i class="fa" :class="exporting == 'PNG' ? 'fa-spinner fa-spin' : 'fa-image'"></i>
						{{ exporting == "PNG" ? "Exporting..." : "Export PNG" }}
					</button>
					<button type="button" class="btn btn-outline-primary" :disabled="!!exporting" @click="export_gltf"
						title="Download the schematic as binary glTF (.glb), e.g. for blender">
						<i class="fa" :class="exporting == 'glTF' ? 'fa-spinner fa-spin' : 'fa-download'"></i>
						{{ exporting == "glTF" ? "Exporting..." : "Export glTF" }}
					</button>
					<router-link :to="detail_link" class="btn btn-outline-secondary">
						<i class="fa fa-arrow-left"></i> Back
					</router-link>
				</div>
			</div>
			<div class="alert alert-danger" v-if="export_error">
				{{ export_error.label }} export failed: {{ export_error.message }}
			</div>
			<div class="alert alert-danger" v-if="view_error">
				Saving the start view failed: {{ view_error }}
			</div>
			<div class="alert alert-success" v-if="view_saved">
				Start view {{ data.search_result.schema.view_camera ? "saved" : "reset" }}, it is used the next time the 3D view is opened.
			</div>
			<div class="card overflow-hidden">
				<schema-viewer ref="viewer" :schema="data.search_result.schema" :camera="url_camera"
					@media="add_media" @unknown_node="add_unknown_node" @missing_media="add_missing_media"/>
			</div>
			<schema-sky-editor class="mt-3" v-if="sky_editor_open && allow_edit(data.search_result.schema)"
				:schema="data.search_result.schema" @preview="preview_sky"
				@saved="sky => sky_saved(data.search_result.schema, sky)"/>
			<p class="small text-muted-bx mt-2 mb-0">
				Click into the view to look around: <kbd>W</kbd> <kbd>A</kbd> <kbd>S</kbd> <kbd>D</kbd> move,
				<kbd>Space</kbd> / <kbd>Shift</kbd> up and down, <kbd>E</kbd> faster, <kbd>Esc</kbd> releases the mouse.
				Nodes without a known definition are shown as unknown blocks.
				<b>Copy link</b> copies a link that opens the view at the current position.
				<template v-if="allow_edit(data.search_result.schema)">
					<b>Set start view</b> saves the current camera position and view direction as the start view for everyone.
					<b>Sky</b> changes the sky (a plain color or a skybox preset) for everyone.
				</template>
			</p>
			<schema-media-licenses class="mt-3" :names="used_media"/>
			<schema-missing-media class="mt-3" :unknown_nodes="unknown_nodes" :missing_media="missing_media"/>
		</template>
	</loading-block>
</template>

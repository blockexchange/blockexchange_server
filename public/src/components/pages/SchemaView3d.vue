<script setup lang="ts">
import { computed, ref, useTemplateRef } from 'vue';

import BreadCrumb from "../Breadcrumb.vue";
import LoadingBlock from "../LoadingBlock.vue";
import EmptyState from "../EmptyState.vue";
import SchemaViewer from "../schemaview/SchemaViewer.vue";
import SchemaMediaLicenses from "../schemaview/SchemaMediaLicenses.vue";
import SchemaMissingMedia from "../schemaview/SchemaMissingMedia.vue";
import { START, USERS, USER_DETAIL, SCHEMA_DETAIL, SCHEMA_VIEW_3D } from "../../util/breadcrumbs";

import { schema_search } from "../../api/schema";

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
				<div class="d-flex gap-2">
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
			<div class="card overflow-hidden">
				<schema-viewer ref="viewer" :schema="data.search_result.schema"
					@media="add_media" @unknown_node="add_unknown_node" @missing_media="add_missing_media"/>
			</div>
			<p class="small text-muted-bx mt-2 mb-0">
				Click into the view to look around: <kbd>W</kbd> <kbd>A</kbd> <kbd>S</kbd> <kbd>D</kbd> move,
				<kbd>Space</kbd> / <kbd>Shift</kbd> up and down, <kbd>E</kbd> faster, <kbd>Esc</kbd> releases the mouse.
				Nodes without a known definition are shown as unknown blocks.
			</p>
			<schema-media-licenses class="mt-3" :names="used_media"/>
			<schema-missing-media class="mt-3" :unknown_nodes="unknown_nodes" :missing_media="missing_media"/>
		</template>
	</loading-block>
</template>

<script setup lang="ts">
import { onMounted, useTemplateRef } from 'vue';
import { createView, type SkyParameters, type Viewer, type ViewerCamera } from "@buckaroobanzay/luanti-viewer";

import { create_schema_viewer_options, get_schema_bounds } from "../../service/schema_viewer";
import type { Schema } from "../../api/types";

const props = defineProps<{
	schema: Schema;
	// start camera, overrides the saved view of the schematic (only read on mount)
	camera?: ViewerCamera | null;
}>();

// media: every media file name the viewer requests (may repeat)
// missing_media: requested media files that don't exist, unknown_node: node names without a definition
const emit = defineEmits<{
	media: [filename: string];
	missing_media: [filename: string];
	unknown_node: [name: string];
}>();

const container = useTemplateRef<HTMLDivElement>("container");
let viewer: Viewer | null = null;
// last reported camera of the viewer
let current_camera: ViewerCamera | null = null;

// the viewer releases its resources once the element is removed from the document
// it starts at the given camera or the saved view of the schematic, if any, with the saved sky (only read on mount)
onMounted(() => {
	viewer = createView(container.value!, {
		...create_schema_viewer_options(props.schema, {
			media: filename => emit("media", filename),
			missing_media: filename => emit("missing_media", filename),
			unknown_node: name => emit("unknown_node", name)
		}),
		camera: props.camera ?? props.schema.view_camera ?? undefined,
		sky: props.schema.view_sky,
		events: {
			camera: camera => current_camera = camera
		}
	});
});

// current camera position and look-at point (node coordinates), null until the viewer reported it
const get_camera = (): ViewerCamera | null => current_camera;

// exports the whole schematic (not only the loaded mapblocks) as binary glTF
const export_gltf = async (): Promise<Blob> => {
	if (!viewer) {
		throw new Error("viewer not ready");
	}
	const bounds = get_schema_bounds(props.schema);
	return viewer.exportGLTF({ minPos: bounds.min, maxPos: bounds.max });
};

// PNG of the current camera view, at the resolution of the canvas
const export_png = async (): Promise<Blob> => {
	if (!viewer) {
		throw new Error("viewer not ready");
	}
	return viewer.screenshot();
};

// changes the sky of the running view (e.g. a preview), null for the regular sky
const set_sky = (sky: SkyParameters | null) => viewer?.setSky(sky);

defineExpose({ export_gltf, export_png, get_camera, set_sky });
</script>

<template>
	<div ref="container" class="bx-viewer"></div>
</template>

<style scoped>
.bx-viewer {
	width: 100%;
	height: 70vh;
	min-height: 400px;
}
</style>

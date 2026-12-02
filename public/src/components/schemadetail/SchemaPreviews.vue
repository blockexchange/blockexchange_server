<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { get_schema_screenshots, schema_screenshot_url } from "../../api/schema";
import type { SchemaScreenshot, SchemaScreenshotKind } from "../../api/types";

const props = defineProps<{
	schema_uid: string;
	schema_name: string;
}>();

const labels: Record<SchemaScreenshotKind, string> = {
	iso_0: "SW",
	iso_90: "SE",
	iso_180: "NE",
	iso_270: "NW",
	map: "Map",
};

// in display order, the first one is the default preview
const screenshots = ref<SchemaScreenshot[]>([]);
const selected_kind = ref<SchemaScreenshotKind | null>(null);

const selected = computed(() => screenshots.value.find(s => s.kind == selected_kind.value) ?? screenshots.value[0]);

// loads the previews again (new uids after a re-render), keeps the selected kind
async function reload() {
	screenshots.value = await get_schema_screenshots(props.schema_uid);
}

watch(() => props.schema_uid, () => {
	selected_kind.value = null;
	reload();
}, { immediate: true });

defineExpose({ reload });
</script>

<template>
	<div class="bx-preview">
		<div class="text-center">
			<img v-if="selected"
				:src="schema_screenshot_url(selected)"
				class="img-fluid"
				:class="{ 'bx-preview-pixelated': selected.kind == 'map' }"
				:alt="selected.title + ' of ' + schema_name"
				:title="selected.title">
		</div>
		<div class="btn-group btn-group-sm d-flex p-2" role="group" aria-label="Preview" v-if="screenshots.length > 1">
			<button v-for="s in screenshots" :key="s.kind"
				type="button" class="btn"
				:class="s.kind == selected?.kind ? 'btn-secondary' : 'btn-outline-secondary'"
				:title="s.title"
				:aria-pressed="s.kind == selected?.kind"
				@click="selected_kind = s.kind">
				<i class="fa fa-fw" :class="s.kind == 'map' ? 'fa-map' : 'fa-cube'"></i>
				{{ labels[s.kind] ?? s.kind }}
			</button>
		</div>
	</div>
</template>

<style scoped>
.bx-preview-pixelated {
	image-rendering: pixelated;
}
</style>
